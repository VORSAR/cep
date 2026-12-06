"""The Python proof's compare: a .py literals entry is applied to the before side before the canonical compare, and a
renamed member's keyword is rewritten only in a call to dataclasses.replace or to an attribute ._replace. Expected
verdicts are written by hand from the rule's text."""

import dataclasses
import json
import unittest

from gate.bench import rename_map, rename_pairing, renamecheck
from gate.bench.rename_map import RenameMap
from gate.bench.renamecheck import Verdict


def rename_map_of(py: tuple[tuple[str, str, str], ...], literals: tuple[dict[str, object], ...] = ()) -> RenameMap:
    """A map of py[] entries (module, object, to) and literals[] entries, read by the loader."""
    data: dict[str, object] = {"schema": 1, "commit": "refactor: names"}
    data["py"] = [{"module": m, "object": o, "to": t} for m, o, t in py]
    if literals:
        data["literals"] = list(literals)
    return rename_map.load_map("test", json.dumps(data).encode())


def compare_changed(before: dict[str, str], after: dict[str, str], rmap: RenameMap) -> Verdict:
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
    """Each .py literals entry is applied to a copy of the before text used only for the canonical forms."""

    def test_literal_matching_the_after_string_is_equal(self) -> None:
        before = {ZZ: 'def zq_old(): ...\nS = "x.zq_old"\n'}
        after = {ZZ: 'def zq_new(): ...\nS = "x.zq_new"\n'}
        verdict = compare_changed(before, after, rename_map_of((ZQ_RENAME,), (ZQ_LITERAL,)))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))
        self.assertEqual((verdict.modules, verdict.statements, verdict.renamed), (1, 2, 1))

    def test_literal_whose_to_is_not_the_after_string_differs(self) -> None:
        before = {ZZ: 'def zq_old(): ...\nS = "x.zq_old"\n'}
        after = {ZZ: 'def zq_new(): ...\nS = "x.zq_other"\n'}
        verdict = compare_changed(before, after, rename_map_of((ZQ_RENAME,), (ZQ_LITERAL,)))
        self.assertEqual((verdict.refused, verdict.differ), ((), ("gate.zz: statement 2 differs",)))


class ReplaceKeywordTest(unittest.TestCase):
    """A renamed field's keyword is rewritten in dataclasses.replace(…) and ._replace(…) only; a repo
    function spelled replace keeps its keywords."""

    def test_repo_replace_keyword_renamed_with_the_field_differs(self) -> None:
        before = {REC: REC_SHAPE.format(field="zq_f", call="zq_f")}
        after = {REC: REC_SHAPE.format(field="zq_g", call="zq_g")}
        verdict = compare_changed(before, after, rename_map_of((REC_FIELD,)))
        self.assertEqual((verdict.refused, verdict.differ), ((), ("pkg.rec: other differs",)))

    def test_repo_replace_keyword_kept_with_the_field_renamed_is_equal(self) -> None:
        before = {REC: REC_SHAPE.format(field="zq_f", call="zq_f")}
        after = {REC: REC_SHAPE.format(field="zq_g", call="zq_f")}
        verdict = compare_changed(before, after, rename_map_of((REC_FIELD,)))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_named_tuple_replace_keyword_is_still_rewritten(self) -> None:
        before = {POINT: POINT_SHAPE.format(field="zq_f")}
        after = {POINT: POINT_SHAPE.format(field="zq_g")}
        verdict = compare_changed(before, after, rename_map_of((("pkg.point", "Point.zq_f", "zq_g"),)))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))


DIRECTIVE = "gate/zd.py"
DIRECTIVE_BODY = "def zq_old():  # noqa: F401\n    return 1\n\n\nX = zq_old()\n"
DIRECTIVE_RENAMED = "def zq_new():  # noqa: F401\n    return 1\n\n\nX = zq_new()\n"
DIRECTIVE_RENAME = ("gate.zd", "zq_old", "zq_new")


class DirectiveCommentTest(unittest.TestCase):
    """A #! line 1, a coding comment on line 1 or 2 and every comment holding a directive are compared, in
    order, by the token rule with spacing exact."""

    def _verdict(self, before: str, after: str) -> Verdict:
        return compare_changed({DIRECTIVE: before}, {DIRECTIVE: after}, rename_map_of((DIRECTIVE_RENAME,)))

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
    """A module whose code reads __doc__, shortDescription or inspect.getdoc keeps its docstrings in the
    canonical form; any other module's docstrings stay out of it."""

    def _verdict(self, reader: str) -> Verdict:
        before = {DOC: DOC_SHAPE.format(usage=USAGE_BEFORE, reader=reader)}
        after = {DOC: DOC_SHAPE.format(usage=USAGE_AFTER, reader=reader).replace("zq_old", "zq_new")}
        return compare_changed(before, after, rename_map_of((DOC_RENAME,)))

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
    """A .py literal that passes the token rule (spacing grows from a space to a newline) but
    leaves the module unparsable is refused, not an internal error."""

    def test_literal_leaving_the_module_unparsable_is_refused(self) -> None:
        literal = {"file": ZZ, "line": 2, "from": '"x zq_old"', "to": '"x\nzq_new"'}
        before = {ZZ: 'def zq_old(): ...\nS = "x zq_old"\n'}
        after = {ZZ: 'def zq_new(): ...\nS = "x zq_new"\n'}
        verdict = compare_changed(before, after, rename_map_of((ZQ_RENAME,), (literal,)))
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
    """Replace imported from dataclasses by name has its keyword rewritten; a repo function
    spelled replace keeps its keywords."""

    def _verdict(self, used_field: str) -> Verdict:
        before = {REC: REC_SHAPE.format(field="zq_f", call="zq_f"), USE: USE_SHAPE.format(field="zq_f")}
        after = {REC: REC_SHAPE.format(field="zq_g", call="zq_f"), USE: USE_SHAPE.format(field=used_field)}
        return compare_changed(before, after, rename_map_of((REC_FIELD,)))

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
    """A module that spells a renamed member's old name as an attribute or a call keyword is compared, though it
    imports nothing from the member's module."""

    def _verdict(self, user: str, used_after: str) -> Verdict:
        shape = MEMBER_USERS[user]
        before = {REC: REC_SHAPE.format(field="zq_f", call="zq_f"), USE: shape.format(field="zq_f")}
        after = {REC: REC_SHAPE.format(field="zq_g", call="zq_f"), USE: shape.format(field=used_after)}
        return compare_changed(before, after, rename_map_of((REC_FIELD,)))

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
        verdict = compare_changed(before, after, rename_map_of((REC_FIELD,)))
        self.assertEqual((verdict.refused, verdict.differ, verdict.modules), ((), (), 2))


PATTERN_USERS = {
    "imported class": ("from pkg.rec import Rec\n\n\ndef check(r):\n    match r:\n", "Rec"),
    "subclass": ("from pkg.rec import Rec\n\n\nclass Sub(Rec):\n    pass\n\n\ndef check(r):\n    match r:\n", "Sub"),
    "class of an untyped object": ("def check(r, kinds):\n    match r:\n", "kinds.Rec"),
    "object": ("def check(r):\n    match r:\n", "object"),
}
PATTERN_BODY = "        case {pattern}({field}=1):\n            return True\n    return False\n"


class ClassPatternTest(unittest.TestCase):
    """A class pattern's keyword names a member, so it is renamed and reached like one."""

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
        return compare_changed(before, after, rename_map_of((REC_FIELD,)))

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


RE_A, RE_B, RE_C, RE_D = "pkg/a.py", "pkg/b.py", "pkg/c.py", "pkg/d.py"
RE_MAP = (("pkg.a", "old", "new"),)
RE_B_CORRECT = "from pkg.a import new\n\n\ndef use():\n    return new()\n"
RE_B_UNCHANGED = "from pkg.a import old\n\n\ndef use():\n    return old()\n"
RE_B_ALIASED = "from pkg.a import new as old\n\n\ndef use():\n    return old()\n"
RE_B_REBOUND = "from pkg.a import other as new\n\n\ndef use():\n    return new()\n"


def _re_a(name: str) -> str:
    return f"def {name}():\n    return 1\n\n\ndef other():\n    return 2\n"


def _re_c(name: str) -> str:
    return f"from pkg import b\n\n\ndef more():\n    return b.{name}()\n"


class ReimportTest(unittest.TestCase):
    """A correct rename reached through a module that imports the object again is equal; every variant
    that leaves one spelling behind, or binds another object, differs."""

    def _differ(self, before: dict[str, str], after: dict[str, str], py: tuple = RE_MAP) -> tuple[str, ...]:
        verdict = compare_changed(before, after, rename_map_of(py))
        self.assertEqual(verdict.refused, ())
        return verdict.differ

    def _through_b(self, b: str, c: str, *, b_before: str = RE_B_UNCHANGED, c_before: str = "") -> tuple[str, ...]:
        before = {RE_A: _re_a("old"), RE_B: b_before, RE_C: c_before or _re_c("old")}
        return self._differ(before, {RE_A: _re_a("new"), RE_B: b, RE_C: c})

    def test_attribute_through_one_reimport_renamed_is_equal(self) -> None:
        self.assertEqual(self._through_b(RE_B_CORRECT, _re_c("new")), ())

    def test_from_import_through_one_reimport_renamed_is_equal(self) -> None:
        shape = "from pkg.b import {n}\n\n\ndef more():\n    return {n}()\n"
        differ = self._through_b(RE_B_CORRECT, shape.format(n="new"), c_before=shape.format(n="old"))
        self.assertEqual(differ, ())

    def test_through_two_reimports_renamed_is_equal(self) -> None:
        between = "from pkg.b import {n}\n\n\ndef between():\n    return {n}()\n"
        last = "from pkg import c\n\n\ndef last():\n    return c.{n}()\n"
        for last_after, expected in (("new", ()), ("old", ("pkg.d: last differs",))):
            with self.subTest(last_after=last_after):
                before = {RE_A: _re_a("old"), RE_B: RE_B_UNCHANGED, RE_C: between.format(n="old")}
                after = {RE_A: _re_a("new"), RE_B: RE_B_CORRECT, RE_C: between.format(n="new")}
                before[RE_D], after[RE_D] = last.format(n="old"), last.format(n=last_after)
                self.assertEqual(self._differ(before, after), expected)

    def test_module_imported_under_an_alias_is_equal(self) -> None:
        shape = "import pkg.a as x\n\n\ndef more():\n    return x.{n}()\n"
        before = {RE_A: _re_a("old"), RE_C: shape.format(n="old")}
        self.assertEqual(self._differ(before, {RE_A: _re_a("new"), RE_C: shape.format(n="new")}), ())

    def test_member_through_a_reimported_class_is_equal(self) -> None:
        shape = "class Widget:\n    def {n}(self):\n        return 1\n"
        hub = "from pkg.a import Widget\n\n\ndef make():\n    return Widget()\n"
        user = "from pkg import b\n\n\ndef more(w):\n    return b.Widget.{n}(w)\n"
        py = (("pkg.a", "Widget.zq_old", "zq_new"),)
        before = {RE_A: shape.format(n="zq_old"), RE_B: hub, RE_C: user.format(n="zq_old")}
        for used, expected in (("zq_new", ()), ("zq_old", ("pkg.c: more differs",))):
            with self.subTest(used=used):
                after = {RE_A: shape.format(n="zq_new"), RE_B: hub, RE_C: user.format(n=used)}
                self.assertEqual(self._differ(before, after, py), expected)

    def test_class_renamed_behind_a_reimport_is_equal(self) -> None:
        shape = "class {n}:\n    def run(self):\n        return 1\n"
        hub = "from pkg.a import {n}\n\n\ndef make():\n    return {n}()\n"
        user = "from pkg import b\n\n\ndef more(w):\n    return b.{n}.run(w)\n"
        before = {RE_A: shape.format(n="Old"), RE_B: hub.format(n="Old"), RE_C: user.format(n="Old")}
        after = {RE_A: shape.format(n="New"), RE_B: hub.format(n="New"), RE_C: user.format(n="New")}
        self.assertEqual(self._differ(before, after, (("pkg.a", "Old", "New"),)), ())

    def test_user_left_on_the_old_attribute_differs(self) -> None:
        self.assertEqual(self._through_b(RE_B_CORRECT, _re_c("old")), ("pkg.c: more differs",))

    def test_reimport_left_on_the_old_name_differs(self) -> None:
        differ = self._through_b(RE_B_UNCHANGED, _re_c("new"))
        self.assertEqual(differ, ("pkg.b: statement 1 differs", "pkg.c: more differs"))

    def test_reimport_of_a_different_object_under_the_new_name_differs(self) -> None:
        self.assertIn("pkg.b: statement 1 differs", self._through_b(RE_B_REBOUND, _re_c("new")))

    def test_reimport_keeping_the_old_name_by_as_differs(self) -> None:
        self.assertIn("pkg.b: statement 1 differs", self._through_b(RE_B_ALIASED, _re_c("new")))

    def test_module_level_assignment_is_refused_as_a_value_use(self) -> None:
        # old = a.old binds b's own name to a's object: a value use, refused whatever b and c do after it.
        shape = "from pkg import a\n\n{b} = a.{n}\n"
        before = {RE_A: _re_a("old"), RE_B: shape.format(b="old", n="old"), RE_C: _re_c("old")}
        for b_after in ("new", "old"):
            with self.subTest(b_after=b_after):
                after = {RE_A: _re_a("new"), RE_B: shape.format(b=b_after, n="new"), RE_C: _re_c("new")}
                self.assertEqual(
                    compare_changed(before, after, rename_map_of(RE_MAP)).refused,
                    ("py[0]: pkg.a:old: used as a value at pkg/b.py:3; its name may be printed",),
                )

    def test_every_pair_of_reimport_and_user_but_the_correct_one_differs(self) -> None:
        hubs = {"correct": RE_B_CORRECT, "unchanged": RE_B_UNCHANGED, "aliased": RE_B_ALIASED, "rebound": RE_B_REBOUND}
        for hub, b in sorted(hubs.items()):
            for used in ("new", "old"):
                with self.subTest(b=hub, c=used):
                    differ = self._through_b(b, _re_c(used))
                    self.assertEqual(differ == (), (hub, used) == ("correct", "new"), differ)

    def test_reimport_that_may_bind_another_object_differs(self) -> None:
        shapes = {
            "conditional import": "from pkg.a import {n}\n\nif __debug__:\n    from pkg.z import old\n",
            "star import": "from pkg.a import {n}\nfrom pkg.z import *\n",
            "global rebound": "from pkg.a import {n}\n\n\ndef put():\n    global old\n    old = 3\n",
            "own new name": "from pkg.a import {n}\n\n\ndef new():\n    return 9\n",
            "own new name by import": "from pkg.a import {n}\nfrom pkg.z import new\n",
        }
        z = "def old():\n    return 3\n\n\ndef new():\n    return 4\n"
        for label, b in sorted(shapes.items()):
            with self.subTest(label):
                before = {RE_A: _re_a("old"), RE_B: b.format(n="old"), RE_C: _re_c("old"), "pkg/z.py": z}
                after = {RE_A: _re_a("new"), RE_B: b.format(n="new"), RE_C: _re_c("new"), "pkg/z.py": z}
                self.assertNotEqual(self._differ(before, after), ())

    def test_user_whose_own_name_takes_the_new_spelling_differs(self) -> None:
        shape = "from pkg.b import {n}\n\n\ndef new():\n    return 9\n\n\ndef more():\n    return {n}()\n"
        differ = self._through_b(RE_B_CORRECT, shape.format(n="new"), c_before=shape.format(n="old"))
        self.assertIn("pkg.c: statement 1 differs", differ)

    def test_importer_whose_own_name_takes_the_new_spelling_differs(self) -> None:
        shape = "from pkg.a import {n}\n\n\ndef new():\n    return 9\n\n\ndef more():\n    return {n}()\n"
        before = {RE_A: _re_a("old"), RE_C: shape.format(n="old")}
        after = {RE_A: _re_a("new"), RE_C: shape.format(n="new")}
        self.assertEqual(self._differ(before, after), ("pkg.c: statement 1 differs",))

    def test_keyword_of_a_call_through_a_reimport_is_renamed(self) -> None:
        shape = (
            "import dataclasses\n\n\n@dataclasses.dataclass\nclass Rec:\n    {f}: int = 0\n\n\n"
            "def run(*, {p}=1):\n    return {p}\n"
        )
        hub = "from pkg.a import Rec, run\n\n\ndef use():\n    return Rec(), run()\n"
        calls = {
            "attribute, field": ("from pkg import b\n", "b.Rec({f}=1)"),
            "from-import, field": ("from pkg.b import Rec\n", "Rec({f}=1)"),
            "alias, field": ("from pkg.b import Rec as R\n", "R({f}=1)"),
            "attribute, parameter": ("from pkg import b\n", "b.run({p}=1)"),
            "from-import, parameter": ("from pkg.b import run\n", "run({p}=1)"),
        }
        before_a = shape.format(f="zq_f", p="zq_p")
        for label, (head, call) in sorted(calls.items()):
            field = "{f}" in call
            py = (("pkg.a", "Rec.zq_f", "zq_g"),) if field else (("pkg.a", "run#zq_p", "zq_q"),)
            after_a = shape.format(f="zq_g", p="zq_p") if field else shape.format(f="zq_f", p="zq_q")
            user = head + "\n\ndef more():\n    return " + call + "\n"
            before = {RE_A: before_a, RE_B: hub, RE_C: user.format(f="zq_f", p="zq_p")}
            for used, expected in (("new", ()), ("old", ("pkg.c: more differs",))):
                with self.subTest(label, used=used):
                    f, p = ("zq_g", "zq_q") if used == "new" else ("zq_f", "zq_p")
                    after = {RE_A: after_a, RE_B: hub, RE_C: user.format(f=f, p=p)}
                    self.assertEqual(self._differ(before, after, py), expected)

    def test_keyword_of_a_call_through_an_uncertain_reimport_differs(self) -> None:
        hub = "from pkg.a import run\n\nif __debug__:\n    from pkg.z import run\n"
        user = "from pkg import b\n\n\ndef more():\n    return b.run({p}=1)\n"
        function = "def run(*, {p}=1):\n    return {p}\n"
        fixed = {RE_B: hub, "pkg/z.py": function.format(p="zq_p")}
        before = {RE_A: function.format(p="zq_p"), RE_C: user.format(p="zq_p"), **fixed}
        for used in ("zq_q", "zq_p"):
            with self.subTest(used=used):
                after = {RE_A: function.format(p="zq_q"), RE_C: user.format(p=used), **fixed}
                differ = self._differ(before, after, (("pkg.a", "run#zq_p", "zq_q"),))
                self.assertEqual(differ, ("pkg.c: more differs",))


if __name__ == "__main__":
    unittest.main()


GEN = "pkg/gen.py"
GEN_SHAPE = (
    "def {helper}(state):\n"
    "    return state\n"
    "\n"
    "\n"
    "def {until}[T]({state}: str, make: T) -> T:\n"
    "    {kept} = {helper}({state})\n"
    "    return make if {kept} else make\n"
    "\n"
    "\n"
    "class {box}[T]:\n"
    "    def {get}(self, v: T) -> T:\n"
    "        held = v\n"
    "        return held\n"
    "\n"
    "\n"
    "def use():\n"
    "    return {until_use}('s', 1), {box_use}().{get_use}(2)\n"
)
GEN_NAMES = {"helper": "named", "until": "until", "state": "state", "kept": "kept", "box": "Box", "get": "zq_peek"}


def _gen(**names: str) -> str:
    """The generic module with names spelled as given (the rest as GEN_NAMES); a use in use() follows its def unless
    named <field>_use."""
    spelled = GEN_NAMES | {k: v for k, v in names.items() if not k.endswith("_use")}
    uses = {f"{k}_use": names.get(f"{k}_use", spelled[k]) for k in ("until", "box", "get")}
    return GEN_SHAPE.format(**spelled, **uses)


class GenericScopeTest(unittest.TestCase):
    """A PEP 695 generic def or class sits inside a type-parameter scope; every lookup descends through it, so a
    module holding one is compared (never an internal error), and its type parameters bind names under the scope
    rules."""

    def _verdict(self, entry: tuple[str, str], after: str) -> Verdict:
        return compare_changed({GEN: _gen()}, {GEN: after}, rename_map_of((("pkg.gen", *entry),)))

    def test_other_function_renamed_beside_generics_is_equal(self) -> None:
        verdict = self._verdict(("named", "require_named"), _gen(helper="require_named"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_generic_function_renamed_is_equal(self) -> None:
        verdict = self._verdict(("until", "wait_until"), _gen(until="wait_until"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_generic_function_use_left_differs(self) -> None:
        verdict = self._verdict(("until", "wait_until"), _gen(until="wait_until", until_use="until"))
        self.assertEqual(verdict.refused, ())
        self.assertNotEqual(verdict.differ, ())

    def test_generic_class_renamed_is_equal(self) -> None:
        verdict = self._verdict(("Box", "Crate"), _gen(box="Crate"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_generic_class_use_left_differs(self) -> None:
        verdict = self._verdict(("Box", "Crate"), _gen(box="Crate", box_use="Box"))
        self.assertEqual(verdict.refused, ())
        self.assertNotEqual(verdict.differ, ())

    def test_generic_class_method_renamed_is_equal(self) -> None:
        verdict = self._verdict(("Box.zq_peek", "zq_fetch"), _gen(get="zq_fetch"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_generic_class_method_use_left_differs(self) -> None:
        verdict = self._verdict(("Box.zq_peek", "zq_fetch"), _gen(get="zq_fetch", get_use="zq_peek"))
        self.assertEqual(verdict.refused, ())
        self.assertNotEqual(verdict.differ, ())

    def test_generic_function_parameter_renamed_is_equal(self) -> None:
        verdict = self._verdict(("until#state", "label"), _gen(state="label"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_generic_function_parameter_use_left_differs(self) -> None:
        after = _gen(state="label").replace("named(label)", "named(state)")
        verdict = self._verdict(("until#state", "label"), after)
        self.assertEqual(verdict.refused, ())
        self.assertNotEqual(verdict.differ, ())

    def test_generic_function_local_renamed_is_equal(self) -> None:
        verdict = self._verdict(("until#kept", "found"), _gen(kept="found"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_generic_function_local_use_left_differs(self) -> None:
        after = _gen(kept="found").replace("if found", "if kept")
        verdict = self._verdict(("until#kept", "found"), after)
        self.assertEqual(verdict.refused, ())
        self.assertNotEqual(verdict.differ, ())

    def test_parameter_renamed_to_its_functions_type_parameter_is_refused(self) -> None:
        verdict = self._verdict(("until#state", "T"), _gen(state="T"))
        self.assertTrue(any(r.startswith('py[0]: "T" is declared at pkg/gen.py:5 ') for r in verdict.refused), verdict)

    def test_method_local_renamed_to_its_classs_type_parameter_is_refused(self) -> None:
        after = _gen().replace("held", "T")
        verdict = self._verdict(("Box.zq_peek#held", "T"), after)
        self.assertTrue(any(r.startswith('py[0]: "T" is declared at pkg/gen.py:10 ') for r in verdict.refused), verdict)

    def test_module_function_renamed_to_a_type_parameter_it_is_used_under_is_refused(self) -> None:
        # both generics' type parameters sit in scopes inside the module function's scope; either refusal is the rule
        verdict = self._verdict(("named", "T"), _gen(helper="T"))
        inside = ('py[0]: "T" is declared at pkg/gen.py:{} in a scope inside pkg.gen:named',)
        self.assertEqual(len(verdict.refused), 1, verdict)
        self.assertIn(verdict.refused[0], (inside[0].format(5), inside[0].format(10)))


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


SCOPE = "pkg/scope.py"
SCOPE_SHAPE = (
    "class KM:\n"
    "    pass\n"
    "\n"
    "\n"
    "class KC:\n"
    "    pass\n"
    "\n"
    "\n"
    "{k} = KM\n"
    "T = KM\n"
    "\n"
    "\n"
    "class Outer:\n"
    "    k = KC\n"
    "\n"
    "    class Inner[S]({base}):\n"
    "        pass\n"
    "\n"
    "    def method[S = {default}](self, a: {note}) -> S:\n"
    "        return a\n"
    "\n"
    "    type Pair[S: {bound}] = list[{alias}]\n"
    "\n"
    "\n"
    "def free[S: {free_bound}](a: S) -> S:\n"
    "    return a\n"
)
SCOPE_NAMES = {"k": "k", "base": "k", "default": "k", "note": "k", "bound": "k", "alias": "T", "free_bound": "k"}


def _scope(**names: str) -> str:
    return SCOPE_SHAPE.format(**(SCOPE_NAMES | names))


class AnnotationScopeTest(unittest.TestCase):
    """An annotation scope (an annotation, a type alias's value, a type parameter's bound, constraints or default, a
    generic class's bases) reads its own type parameters, then the namespace of the class it is written in, then the
    enclosing functions, then the module (PEP 695, checked against python3.15). The module's k is renamed to kind;
    each Outer use names Outer.k (KC) and keeps its spelling, free's bound names the module's k and follows it."""

    RENAME = (("pkg.scope", "k", "kind"),)

    def _verdict(self, after: str) -> Verdict:
        return compare_changed({SCOPE: _scope()}, {SCOPE: after}, rename_map_of(self.RENAME))

    def test_class_uses_kept_and_module_bound_renamed_is_equal(self) -> None:
        verdict = self._verdict(_scope(k="kind", free_bound="kind"))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_module_bound_left_differs(self) -> None:
        verdict = self._verdict(_scope(k="kind"))
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("pkg.scope: free differs",))

    def test_a_class_use_renamed_to_the_module_name_differs(self) -> None:
        for field, owner in (("base", "Outer"), ("default", "Outer"), ("note", "Outer"), ("bound", "Outer")):
            with self.subTest(field=field):
                verdict = self._verdict(_scope(k="kind", free_bound="kind", **{field: "kind"}))
                self.assertEqual(verdict.refused, ())
                self.assertEqual(verdict.differ, (f"pkg.scope: {owner} differs",))

    def test_the_generic_base_and_method_annotation_renamed_to_the_module_name_differ(self) -> None:
        # The generic base and the method annotation inside Outer read the class's k (KC); renamed to kind they would
        # read the module's renamed k (KM), so Outer differs
        verdict = self._verdict(_scope(k="kind", free_bound="kind", base="kind", note="kind"))
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("pkg.scope: Outer differs",))

    def test_a_class_type_alias_s_type_parameter_is_not_the_module_name(self) -> None:
        before = "T = 1\n\n\nclass Box:\n    type Pair[T] = list[T]\n"
        rmap = rename_map_of((("pkg.scope", "T", "U"),))
        kept = before.replace("T = 1", "U = 1")
        verdict = compare_changed({SCOPE: before}, {SCOPE: kept}, rmap)
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))
        verdict = compare_changed({SCOPE: before}, {SCOPE: kept.replace("list[T]", "list[U]")}, rmap)
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("pkg.scope: Box differs",))


FORMS = (
    ("a lambda", "(lambda v: v)(1)"),
    ("a generator expression", "next(v for v in (1,))"),
    ("a list comprehension", "[v for v in (1,)][0]"),
    ("a set comprehension", "{v for v in (1,)}.pop()"),
    ("a dict comprehension", "{v: v for v in (1,)}[1]"),
)
PLACES = (
    ("an argument annotation", "def f(a: {e}):\n    return a\n", 5),
    ("a return annotation", "def f() -> {e}:\n    return 1\n", 5),
    ("a variable annotation", "x: {e} = 1\n", 5),
    ("a type alias's value", "type A = list[{e}]\n", 5),
    ("a type parameter's bound", "def f[S: {e}](a: S) -> S:\n    return a\n", 5),
    ("a type parameter's default", "class C[S = {e}]:\n    pass\n", 5),
)

LAMBDA_REFUSAL = f"py: a lambda in an annotation scope at {SCOPE}:{{line}}; the proof does not resolve its names"


class AnnotationScopeFormTest(unittest.TestCase):
    """A lambda, generator expression or comprehension in an annotation scope reads names under rules of its own (its
    body does not see the class namespace the scope sees; a lambda's parameters are no ast.Name): a py map over a tree
    holding one is refused, naming the place: never an internal error, and never a body name in one following a module
    rename."""

    def test_every_form_in_every_place_is_refused(self) -> None:
        for form, expression in FORMS:
            for place, shape, line in PLACES:
                with self.subTest(form=form, place=place):
                    text = "def zq_old():\n    return 1\n\n\n" + shape.format(e=expression)
                    renamed = text.replace("zq_old", "zq_new")
                    verdict = compare_changed(
                        {SCOPE: text}, {SCOPE: renamed}, rename_map_of((("pkg.scope", "zq_old", "zq_new"),))
                    )
                    self.assertEqual(
                        verdict.refused,
                        (f"py: {form} in an annotation scope at {SCOPE}:{line}; the proof does not resolve its names",),
                    )

    def test_a_lambda_body_name_following_a_module_rename_is_refused(self) -> None:
        before = "x = 1\n\n\ndef f(a: (lambda x: x)(1)):\n    return a\n"
        after = "y = 1\n\n\ndef f(a: (lambda x: y)(1)):\n    return a\n"
        verdict = compare_changed({SCOPE: before}, {SCOPE: after}, rename_map_of((("pkg.scope", "x", "y"),)))
        self.assertEqual(verdict.refused, (LAMBDA_REFUSAL.format(line=4),))

    def test_a_lambda_outside_an_annotation_scope_is_compared(self) -> None:
        before = "def old():\n    return 1\n\n\ndef f(a=lambda: old()):\n    return a\n"
        verdict = compare_changed(
            {SCOPE: before}, {SCOPE: before.replace("old", "new")}, rename_map_of((("pkg.scope", "old", "new"),))
        )
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_a_lambda_in_a_generic_class_s_bases_is_refused(self) -> None:
        # before the rule an internal error (KeyError): the lambda's table sits in the type-parameter scope
        text = "def zq_old():\n    return 1\n\n\nclass C[S]((lambda: object)()):\n    pass\n"
        rmap = rename_map_of((("pkg.scope", "zq_old", "zq_new"),))
        verdict = compare_changed({SCOPE: text}, {SCOPE: text.replace("zq_old", "zq_new")}, rmap)
        self.assertEqual(verdict.refused, (LAMBDA_REFUSAL.format(line=5),))


class ClassComprehensionTest(unittest.TestCase):
    """A list, set or dict comprehension in a class body is inlined (PEP 709): the symbol table merges its names into
    the class's, yet outside its first iterable it does not see the class's names (checked against python3.15). A
    py map over a tree where that reading differs from the walk's is refused, naming the place: a name the class binds
    read there, or a lambda or generator expression there reading a name the comprehension binds."""

    RENAME = (("pkg.scope", "v", "w"),)

    def _verdict(self, before: str, after: str) -> Verdict:
        return compare_changed({SCOPE: before}, {SCOPE: after}, rename_map_of(self.RENAME))

    def test_a_class_name_read_inside_is_refused(self) -> None:
        before = "v = 1\n\n\nclass C:\n    v = 2\n    xs = [v for _ in range(1)]\n"
        refusal = (
            f'py: a comprehension in a class body at {SCOPE}:6 reads "v", a name its class binds, which it does not '
            "see; the proof does not resolve it"
        )
        for after in (before.replace("v = 1", "w = 1"), before.replace("v = 1", "w = 1").replace("[v for", "[w for")):
            with self.subTest(after=after):
                self.assertEqual(self._verdict(before, after).refused, (refusal,))

    def test_a_lambda_reading_the_comprehension_s_name_is_refused(self) -> None:
        before = "v = 0\n\n\nclass C:\n    ys = [(lambda: v)() for v in range(3)]\n"
        after = before.replace("v = 0", "w = 0").replace("lambda: v", "lambda: w")
        refusal = (
            f"py: a lambda in a comprehension in a class body at {SCOPE}:5 reads a name the comprehension binds; the "
            "proof does not resolve it"
        )
        self.assertEqual(self._verdict(before, after).refused, (refusal,))

    def test_a_class_name_read_by_a_nested_scope_s_first_part_is_refused(self) -> None:
        # A generator expression's first iterable and a lambda's defaults inside the
        # comprehension are evaluated in its scope, which does not see the class (python3.15: C.Y == [[1, 2]])
        for line, expression in (
            ("list(i for i in v)", "[list(i for i in v) for _ in range(1)]"),
            ("(lambda a=v: a)()", "[(lambda a=v: a)() for _ in range(1)]"),
            ("(lambda *, a=v: a)()", "[(lambda *, a=v: a)() for _ in range(1)]"),
        ):
            with self.subTest(line=line):
                before = f"v = [1, 2]\n\n\nclass C:\n    v = [9]\n    Y = {expression}\n"
                refusal = (
                    f'py: a comprehension in a class body at {SCOPE}:6 reads "v", a name its class binds, which it '
                    "does not see; the proof does not resolve it"
                )
                self.assertEqual(self._verdict(before, before.replace("v = [1, 2]", "w = [1, 2]")).refused, (refusal,))

    def test_the_first_iterable_and_the_comprehension_s_own_names_are_compared(self) -> None:
        before = (
            "v = 1\n\n\nclass C:\n    k = 2\n    xs = [u for u in [k]]\n    ys = [(lambda: v)() for _ in range(1)]\n"
            "    zs = [x for x in (y for y in [k])]\n    ws = [(lambda a=u: a)() for u in range(1)]\n"
            "    us = [list(i for i in u) for u in [[1]]]\n"
        )
        after = before.replace("v = 1", "w = 1").replace("lambda: v", "lambda: w")
        verdict = self._verdict(before, after)
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))
