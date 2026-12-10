"""The Python proof's members: an attribute resolved through self, cls and a repo class's bases; a member rename
refused where another owner spells it (no class-private extension), linked to its overrides; dataclass and NamedTuple
fields and keywords that cannot be bound to a class; a parameter of a function used as a value. Every expected line is
written by hand from the rule's text."""

import ast
import contextlib
import importlib
import importlib.abc
import importlib.machinery
import importlib.util
import io
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

from gate.bench import (
    rename_escapes,
    rename_lookups,
    rename_map,
    rename_members,
    rename_repo,
    rename_scopes,
    renamecheck,
)

MODULE = "gate.canary.members"
PATH = "gate/canary/members.py"


def _line_of(source: str, text: str) -> int:
    """The 1-based number of the first source line containing text."""
    return next(n for n, line in enumerate(source.splitlines(), 1) if text in line)


def _py_map(*entries: tuple[str, str]) -> rename_map.RenameMap:
    """A map of py[] entries of MODULE (object, to)."""
    return rename_map.load_map(
        "test",
        (
            '{"schema":1,"commit":"refactor: names","py":['
            + ",".join(f'{{"module":"{MODULE}","object":"{o}","to":"{t}"}}' for o, t in entries)
            + "]}"
        ).encode(),
    )


def _member_refusals(source: str, *entries: tuple[str, str]) -> tuple[list[str], list[str]]:
    """member_refusals over one module, every entry resolved first."""
    index = rename_scopes.index_modules({PATH: source})
    rmap = _py_map(*entries)
    resolved, refused = rename_scopes.resolve_entries(index, rmap)
    if refused:
        raise AssertionError(f"entries not resolved: {refused}")
    return rename_members.member_refusals(index, rmap, resolved)


def _refusals_over(
    sources: dict[str, str], *entries: tuple[str, str, str], schema: int = 1
) -> tuple[list[str], list[str]]:
    """member_refusals over several modules (path to source), each entry (module, object, to) resolved first."""
    index = rename_scopes.index_modules(sources)
    rmap = rename_map.load_map(
        "test",
        (
            f'{{"schema":{schema},"commit":"refactor: names","py":['
            + ",".join(f'{{"module":"{m}","object":"{o}","to":"{t}"}}' for m, o, t in entries)
            + "]}"
        ).encode(),
    )
    resolved, refused = rename_scopes.resolve_entries(index, rmap)
    if refused:
        raise AssertionError(f"entries not resolved: {refused}")
    return rename_members.member_refusals(index, rmap, resolved)


def _references_on(source: str, text: str) -> list[tuple[str, object]]:
    """Each resolved Name or Attribute on the first line containing text, as (its source, its target)."""
    index = rename_scopes.index_modules({PATH: source})
    found = rename_scopes.references(index, MODULE)
    line = _line_of(source, text)
    nodes = sorted((n for n in found if n.lineno == line), key=lambda n: (n.col_offset, n.end_col_offset))
    return [(ast.unparse(n), found[n]) for n in nodes]


HIERARCHY = """\
class Base:
    LIMIT = 3

    def tidy(self):
        return self.LIMIT

    @classmethod
    def make(cls):
        return cls.LIMIT


class Child(Base):
    def size(self):
        self.level = 1
        return self.tidy(), Child.LIMIT, self.level, self.nothing, other.tidy

    def made(self):
        return Child().tidy
"""


def _member(scope: tuple[str, ...], name: str) -> rename_scopes.Binding:
    return rename_scopes.Binding(MODULE, scope, name)


class AttributeTest(unittest.TestCase):
    """X.attr through a repo class or self/cls and the class's repo bases in MRO order; anything
    else ?.attr."""

    def test_attribute_resolves_through_self_and_mro(self) -> None:
        receiver = rename_scopes.Binding(MODULE, ("Child", "size"), "self", 0)
        self.assertEqual(
            _references_on(HIERARCHY, "return self.tidy(), Child.LIMIT"),
            [
                ("self", receiver),
                ("self.tidy", _member(("Base",), "tidy")),
                ("Child", _member((), "Child")),
                ("Child.LIMIT", _member(("Base",), "LIMIT")),
                ("self", receiver),
                ("self.level", _member(("Child",), "level")),
                ("self", receiver),
                ("self.nothing", rename_scopes.Unresolved("nothing", "attribute")),
                ("other", rename_scopes.Unresolved("other", "unbound")),
                ("other.tidy", rename_scopes.Unresolved("tidy", "attribute")),
            ],
        )
        self.assertEqual(
            _references_on(HIERARCHY, "return cls.LIMIT"),
            [
                ("cls", rename_scopes.Binding(MODULE, ("Base", "make"), "cls", 0)),
                ("cls.LIMIT", _member(("Base",), "LIMIT")),
            ],
        )
        self.assertEqual(
            _references_on(HIERARCHY, "return Child().tidy"),
            [("Child", _member((), "Child")), ("Child().tidy", rename_scopes.Unresolved("tidy", "attribute"))],
        )


SHARED = """\
import argparse


class Box:
    def __init__(self):
        self._cache = {}
        self.label = ""

    def tidy(self):
        return self._cache, self.label


class Shelf:
    def __init__(self):
        self._store = []

    def tidy(self):
        return self._store
"""

SHELF_CACHE = """\
class Box:
    def __init__(self):
        self._cache = {}


class Shelf:
    def __init__(self):
        self._cache = []
"""

ESCAPING = """\
class Box:
    def __init__(self):
        self.total = 0


class Tally:
    total = 0


def report(found):
    return found.total


def make():
    return report(Box())
"""


class SharedSpellingTest(unittest.TestCase):
    """A member whose old or new spelling another repo class, a builtin type or an imported standard-library class
    spells is refused: there is no class-private extension."""

    def test_method_whose_attribute_another_class_spells_is_refused(self) -> None:
        refused, linked = _member_refusals(SHARED, ("Box.tidy", "clean"))
        self.assertEqual(
            refused,
            [
                f'py[0]: {MODULE}:Box.tidy: the attribute "tidy" is also spelled by {MODULE}:Shelf.tidy; nothing '
                "types it apart"
            ],
        )
        self.assertEqual(linked, [])

    def test_shared_spelling_attribute_rename_is_refused(self) -> None:
        refused, _ = _member_refusals(SHELF_CACHE, ("Box._cache", "_memo"))
        self.assertEqual(
            refused,
            [
                f'py[0]: {MODULE}:Box._cache: the attribute "_cache" is also spelled by {MODULE}:Shelf._cache; '
                "nothing types it apart"
            ],
        )

    def test_unshared_attribute_rename_is_equal(self) -> None:
        self.assertEqual(_member_refusals(SHARED, ("Box._cache", "_memo")), ([], []))

    def test_rename_onto_another_owners_spelling_is_refused(self) -> None:
        refused, _ = _member_refusals(SHARED, ("Box._cache", "_store"), ("Box.label", "parse_args"))
        self.assertEqual(
            refused,
            [
                f'py[0]: {MODULE}:Box._cache: the attribute "_store" is also spelled by {MODULE}:Shelf._store; '
                "nothing types it apart",
                f'py[1]: {MODULE}:Box.label: the attribute "parse_args" is also spelled by '
                "argparse.ArgumentParser.parse_args; nothing types it apart",
            ],
        )
        refused, _ = _member_refusals(SHARED, ("Box.label", "join"))
        self.assertEqual(
            refused,
            [
                f'py[0]: {MODULE}:Box.label: the attribute "join" is also spelled by builtins.bytearray.join; '
                "nothing types it apart"
            ],
        )

    def test_escaping_instance_attribute_with_shared_spelling_is_refused(self) -> None:
        refused, _ = _member_refusals(ESCAPING, ("Box.total", "amount"))
        self.assertEqual(
            refused,
            [
                f'py[0]: {MODULE}:Box.total: the attribute "total" is also spelled by {MODULE}:Tally.total; '
                "nothing types it apart"
            ],
        )

    def test_class_attribute_shadowed_by_instance_attribute_is_refused(self) -> None:
        source = "class Gauge:\n    level = 0\n\n    def bump(self):\n        self.level = 1\n"
        refused, _ = _member_refusals(source, ("Gauge.level", "height"))
        self.assertEqual(
            refused,
            [
                f'py[0]: {MODULE}:Gauge.level: "level" is both a class attribute and an instance attribute of '
                f"{MODULE}:Gauge"
            ],
        )


OVERRIDE = """\
class Base:
    def tidy(self):
        return 1


class Child(Base):
    def tidy(self):
        return 2


class Grandchild(Child):
    pass
"""


class OverrideTest(unittest.TestCase):
    """A member's overrides in repo subclasses are linked; each is its own entry with the same to."""

    def test_override_in_subclass_is_linked(self) -> None:
        refused, linked = _member_refusals(OVERRIDE, ("Base.tidy", "clean"), ("Child.tidy", "clean"))
        self.assertEqual(refused, [])
        self.assertEqual(linked, [f"linked {MODULE}:Child.tidy -> clean"])

    def test_override_missing_from_map_is_refused(self) -> None:
        refused, linked = _member_refusals(OVERRIDE, ("Base.tidy", "clean"))
        self.assertEqual(
            refused,
            [
                f"py[0]: {MODULE}:Base.tidy is linked to {MODULE}:Child.tidy (overrides it); add it to the map with "
                "the same to"
            ],
        )
        self.assertEqual(linked, [])


POINT = """\
import dataclasses


@dataclasses.dataclass
class Point:
    x: int
    left: int

    @classmethod
    def origin(cls):
        return cls(x=0, left=0)


def move(p):
    return dataclasses.replace(p, left=1)
"""

PIXEL = """\
import dataclasses
from typing import NamedTuple


@dataclasses.dataclass(frozen=True)
class Point:
    x: int


class Pixel(NamedTuple):
    x: int


def move(p):
    return dataclasses.replace(p, x=1)
"""

RECORD = """\
from dataclasses import asdict, dataclass


@dataclass
class Record:
    label: str


def dump(r: Record):
    return asdict(r)
"""


class FieldTest(unittest.TestCase):
    """A dataclass or NamedTuple field whose keyword cannot be bound to a class, or whose names become data."""

    def test_dataclass_field_with_unbound_call_target_is_refused(self) -> None:
        line = _line_of(POINT, "return cls(x=0")
        refused, _ = _member_refusals(POINT, ("Point.x", "across"))
        self.assertEqual(
            refused,
            [f"py[0]: {MODULE}:Point.x: cls(…, x=…) at {PATH}:{line} cannot be bound to a class"],
        )

    def test_dataclass_field_replace_with_two_candidate_classes_is_refused(self) -> None:
        line = _line_of(PIXEL, "dataclasses.replace(p, x=1)")
        refused, _ = _member_refusals(PIXEL, ("Point.x", "across"))
        self.assertEqual(
            refused,
            [
                f'py[0]: {MODULE}:Point.x: the attribute "x" is also spelled by {MODULE}:Pixel.x; nothing types it '
                "apart",
                f"py[0]: {MODULE}:Point.x: replace(…, x=…) at {PATH}:{line} cannot be bound to a class",
            ],
        )

    def test_dataclass_field_reaching_asdict_is_refused(self) -> None:
        line = _line_of(RECORD, "return asdict(r)")
        refused, _ = _member_refusals(RECORD, ("Record.label", "caption"))
        self.assertEqual(
            refused,
            [f"py[0]: {MODULE}:Record.label: asdict at {PATH}:{line} makes the field names data"],
        )


TAG = """\
from typing import NamedTuple


class Tag(NamedTuple):
    label: str


def show(t: Tag):
    return Tag(label="x").label, t.label
"""


class NamedTupleFieldTest(unittest.TestCase):
    """A NamedTuple field is refused when the class, or an instance that can be it, reaches ._asdict(), ._fields,
    ._field_defaults or ._make(…) in a module that refers to the class (the field names become data)."""

    def test_namedtuple_field_reaching_asdict_method_is_refused(self) -> None:
        source = TAG + "\n\ndef dump(t: Tag):\n    return t._asdict()\n"
        line = _line_of(source, "return t._asdict()")
        refused, _ = _member_refusals(source, ("Tag.label", "caption"))
        self.assertEqual(
            refused,
            [f"py[0]: {MODULE}:Tag.label: t._asdict at {PATH}:{line} makes the field names data"],
        )

    def test_namedtuple_field_reaching_fields_is_refused(self) -> None:
        source = TAG + "\n\ndef names():\n    return Tag._fields\n"
        line = _line_of(source, "return Tag._fields")
        refused, _ = _member_refusals(source, ("Tag.label", "caption"))
        self.assertEqual(
            refused,
            [f"py[0]: {MODULE}:Tag.label: Tag._fields at {PATH}:{line} makes the field names data"],
        )

    def test_namedtuple_field_without_data_use_is_equal(self) -> None:
        self.assertEqual(_member_refusals(TAG, ("Tag.label", "caption")), ([], []))


SHAPES = "gate.canary.shapes"
KIT = "gate.canary.kit"

REEXPORTED = {
    "gate/canary/shapes.py": "class Shape:\n    def tidy(self):\n        return 1\n",
    "gate/canary/kit.py": f"from {SHAPES} import Shape\n",
    PATH: f"from {KIT} import Shape\n\n\nclass Square(Shape):\n    def tidy(self):\n        return 2\n",
}

UNRESOLVED_BASES = """\
def make_base():
    return object


class Gauge(make_base()):
    def bump(self):
        return 1


class Meter(Gauge):
    def tally(self):
        return 2


class Panel(Mixin):
    def draw(self):
        return 3
"""

STDLIB_BASE = """\
import argparse


class Shelf(argparse.Namespace):
    def __init__(self):
        super().__init__()
        self._cache = {}
"""


class BaseTest(unittest.TestCase):
    """A base re-exported by another module is followed to its class; a base that is neither a repo class nor a
    builtin or standard-library class refuses a member rename of its class and of any class with it in its MRO."""

    def test_override_through_reexported_base_is_linked(self) -> None:
        refused, linked = _refusals_over(REEXPORTED, (SHAPES, "Shape.tidy", "clean"), (MODULE, "Square.tidy", "clean"))
        self.assertEqual(refused, [])
        self.assertEqual(linked, [f"linked {MODULE}:Square.tidy -> clean"])

    def test_member_of_class_with_unresolved_base_is_refused(self) -> None:
        call = _line_of(UNRESOLVED_BASES, "class Gauge(make_base())")
        name = _line_of(UNRESOLVED_BASES, "class Panel(Mixin)")
        refused, _ = _member_refusals(
            UNRESOLVED_BASES, ("Gauge.bump", "nudge"), ("Meter.tally", "reckon"), ("Panel.draw", "paint")
        )
        self.assertEqual(
            refused,
            [
                f"py[0]: {MODULE}:Gauge.bump: {MODULE}:Gauge has a base the proof cannot resolve (make_base() at "
                f"{PATH}:{call})",
                f"py[1]: {MODULE}:Meter.tally: {MODULE}:Gauge has a base the proof cannot resolve (make_base() at "
                f"{PATH}:{call})",
                f"py[2]: {MODULE}:Panel.draw: {MODULE}:Panel has a base the proof cannot resolve (Mixin at "
                f"{PATH}:{name})",
            ],
        )

    def test_member_of_class_with_stdlib_base_is_equal(self) -> None:
        self.assertEqual(_member_refusals(STDLIB_BASE, ("Shelf._cache", "_memo")), ([], []))


SCALE = """\
def scale(d, factor=2):
    return d * factor


def direct(base):
    return scale(base), scale(d=base, factor=3)


def apply(base):
    return list(map(scale, base))
"""

SINK = """\
class Sink:
    def emit(self, line):
        return line


def forward(target, options):
    return target.emit(**options)


class Relay(Sink):
    def again(self):
        return self.emit(line=1)
"""


class ParameterTest(unittest.TestCase):
    """A parameter rename refused when its function is used as a value, or, for a method, when an
    unresolved .f(…) call passes the keyword or **."""

    def test_parameter_of_function_used_as_value_is_refused(self) -> None:
        line = _line_of(SCALE, "map(scale, base)")
        refused, _ = _member_refusals(SCALE, ("scale#d", "amount"))
        self.assertEqual(
            refused,
            [
                f"py[0]: {MODULE}:scale#d: scale is used as a value at {PATH}:{line}; a keyword call through it "
                "cannot be bound"
            ],
        )

    def test_parameter_passed_through_double_star_to_method_is_refused(self) -> None:
        line = _line_of(SINK, "target.emit(**options)")
        refused, _ = _member_refusals(SINK, ("Sink.emit#line", "text"))
        self.assertEqual(
            refused,
            [
                f"py[0]: {MODULE}:Sink.emit#line: target.emit is used as a value at {PATH}:{line}; a keyword call "
                "through it cannot be bound"
            ],
        )

    def test_parameter_of_directly_called_function_is_equal(self) -> None:
        source = SCALE.replace("return list(map(scale, base))", "return [scale(b) for b in base]")
        self.assertEqual(_member_refusals(source, ("scale#d", "amount")), ([], []))


TEST_MODULE = "gate.x.tests.test_thing"
TEST_PATH = "gate/x/tests/test_thing.py"

THING_TESTS = """\
import unittest


class TestThing(unittest.TestCase):
    def test_old(self):
        self.assertEqual(check_x(), 1)

    def helper(self):
        return 1


def check_x():
    return 1
"""

CASE_BASE = """\
import unittest


class Base(unittest.TestCase):
    pass
"""

DERIVED_TESTS = """\
from gate.x.base import Base


class TestY(Base):
    def test_a(self):
        pass
"""


def _test_refusal(i: int, key: str, old: str, new: str) -> str:
    return f"py[{i}]: {key}: {old} → {new} renames a test (unittest finds tests by name)"


class RenamedTestTest(unittest.TestCase):
    """No rename map entry may rename a test: one that renames a TestCase class, or a test-named def of a test*.py
    module, is refused whichever side holds the test name."""

    def test_test_method_renamed_away_is_refused(self) -> None:
        refused, _ = _refusals_over({TEST_PATH: THING_TESTS}, (TEST_MODULE, "TestThing.test_old", "check_old"))
        self.assertEqual(refused, [_test_refusal(0, f"{TEST_MODULE}:TestThing.test_old", "test_old", "check_old")])

    def test_helper_renamed_to_a_test_name_is_refused(self) -> None:
        refused, _ = _refusals_over({TEST_PATH: THING_TESTS}, (TEST_MODULE, "check_x", "test_x"))
        self.assertEqual(refused, [_test_refusal(0, f"{TEST_MODULE}:check_x", "check_x", "test_x")])

    def test_testcase_class_renamed_is_refused(self) -> None:
        refused, _ = _refusals_over({TEST_PATH: THING_TESTS}, (TEST_MODULE, "TestThing", "ThingCases"))
        self.assertEqual(refused, [_test_refusal(0, f"{TEST_MODULE}:TestThing", "TestThing", "ThingCases")])

    def test_testcase_class_through_repo_base_renamed_is_refused(self) -> None:
        sources = {"gate/x/base.py": CASE_BASE, TEST_PATH: DERIVED_TESTS}
        refused, _ = _refusals_over(sources, (TEST_MODULE, "TestY", "CheckY"))
        self.assertEqual(refused, [_test_refusal(0, f"{TEST_MODULE}:TestY", "TestY", "CheckY")])

    def test_non_test_method_of_testcase_renamed_is_equal(self) -> None:
        self.assertEqual(
            _refusals_over({TEST_PATH: THING_TESTS}, (TEST_MODULE, "TestThing.helper", "assist")), ([], [])
        )

    def test_test_named_function_outside_test_module_renamed_is_equal(self) -> None:
        source = "def test_like():\n    return 1\n"
        self.assertEqual(
            _refusals_over({"gate/x/probe.py": source}, ("gate.x.probe", "test_like", "probe_like")), ([], [])
        )


def _kind_refusal(i: int, key: str, old: str, new: str) -> str:
    return f"py[{i}]: {key}: {old} → {new} changes whether it is a test"


TWO_TESTS = """\
import unittest


class TestThing(unittest.TestCase):
    def test_a(self):
        self.assertEqual(1, 1)

    def test_b(self):
        self.assertEqual(2, 2)
"""


class SchemaTwoRenamedTestTest(unittest.TestCase):
    """A schema-2 map renames tests: a test method or a TestCase class may take a new name that keeps it a test; a
    rename that makes a test of a helper, or a helper of a test, is refused."""

    def refusals(self, source: str, obj: str, to: str) -> list[str]:
        return _refusals_over({TEST_PATH: source}, (TEST_MODULE, obj, to), schema=2)[0]

    def test_test_method_renamed_to_another_test_name_is_equal(self) -> None:
        self.assertEqual(self.refusals(THING_TESTS, "TestThing.test_old", "test_sums"), [])

    def test_testcase_class_renamed_is_equal(self) -> None:
        self.assertEqual(self.refusals(THING_TESTS, "TestThing", "ThingCases"), [])

    def test_test_method_renamed_to_a_name_unittest_does_not_run_is_refused(self) -> None:
        self.assertEqual(
            self.refusals(THING_TESTS, "TestThing.test_old", "check_old"),
            [_kind_refusal(0, f"{TEST_MODULE}:TestThing.test_old", "test_old", "check_old")],
        )

    def test_helper_method_renamed_to_a_test_name_is_refused(self) -> None:
        self.assertEqual(
            self.refusals(THING_TESTS, "TestThing.helper", "test_helper"),
            [_kind_refusal(0, f"{TEST_MODULE}:TestThing.helper", "helper", "test_helper")],
        )

    def test_module_function_renamed_to_a_test_name_is_refused(self) -> None:
        self.assertEqual(
            self.refusals(THING_TESTS, "check_x", "test_x"),
            [_kind_refusal(0, f"{TEST_MODULE}:check_x", "check_x", "test_x")],
        )

    def test_test_method_renamed_onto_another_test_of_its_class_is_refused(self) -> None:
        self.assertNotEqual(self.refusals(TWO_TESTS, "TestThing.test_a", "test_b"), [])

    def test_schema_1_still_refuses_a_test_rename(self) -> None:
        refused, _ = _refusals_over({TEST_PATH: THING_TESTS}, (TEST_MODULE, "TestThing.test_old", "test_sums"))
        self.assertEqual(refused, [_test_refusal(0, f"{TEST_MODULE}:TestThing.test_old", "test_old", "test_sums")])


NAMESPACE_OWNER = """\
import types


class Widget:
    def __init__(self) -> None:
        self.zq_old = 1


def flag() -> int:
    ns = types.SimpleNamespace(zq_old=2)
    return ns.zq_old
"""

NAMEDTUPLE_OWNER = """\
import collections
from collections import namedtuple


class Widget:
    def __init__(self) -> None:
        self.zq_old = 1


def flag() -> int:
    p = collections.namedtuple("P", "zq_old y")(1, 2)
    return p.zq_old


def other() -> int:
    q = namedtuple("Q", ["zq_old"])(3)
    return q.zq_old
"""

GETATTR_OWNER = """\
class Widget:
    def __init__(self) -> None:
        self.zq_old = 1


def flag(o) -> tuple[int, int]:
    return getattr(o, "zq_old"), o.zq_old
"""


NEW_SPELLING_OWNER = """\
import types


class Widget:
    def __init__(self) -> None:
        self.zq_old = 1


def flag(o) -> int:
    return o.zq_new


def build():
    return types.SimpleNamespace(zq_new=2)
"""


def _dynamic_refusal(where: str, line: int) -> str:
    return (
        f"py[0]: {MODULE}:Widget.zq_old: an unresolved ?.zq_old may belong to {where} ({PATH}:{line}), not only to "
        f"{MODULE}:Widget"
    )


def _new_dynamic_refusal(where: str, line: int) -> str:
    return (
        f"py[0]: {MODULE}:Widget.zq_old: an unresolved ?.zq_new may belong to {where} ({PATH}:{line}) and could reach "
        f"{MODULE}:Widget.zq_new after the rename"
    )


def _built_type_source(spelling: str, imports: str, call: str) -> str:
    """Widget.zq_old, an unresolved ?.<spelling>, and a type built at run time by call."""
    return (
        f"{imports}\n\n\nclass Widget:\n    def __init__(self) -> None:\n        self.zq_old = 1\n\n\n"
        f"def flag(o):\n    return o.{spelling}\n\n\ndef build():\n    return {call}  # built\n"
    )


class BuiltTypeTest(unittest.TestCase):
    """A typing.NamedTuple field, an enum member and a type(…) attribute, each made by a call, are attributes of
    an object built at run time, for the old spelling and the new."""

    def assert_refused(self, imports: str, call: str, where: str) -> None:
        """call (its <m> the spelling) is refused as where, for the old and the new spelling; with another name there,
        neither is."""
        for spelling, refusal in (("zq_old", _dynamic_refusal), ("zq_new", _new_dynamic_refusal)):
            with self.subTest(spelling=spelling):
                source = _built_type_source(spelling, imports, call.replace("<m>", spelling))
                refused, _ = _member_refusals(source, ("Widget.zq_old", "zq_new"))
                self.assertEqual(refused, [refusal(where.replace("<m>", spelling), _line_of(source, "# built"))])
            with self.subTest(spelling=spelling, neighbour="another name"):
                source = _built_type_source(spelling, imports, call.replace("<m>", "zq_other"))
                self.assertEqual(_member_refusals(source, ("Widget.zq_old", "zq_new")), ([], []))

    def test_typing_namedtuple_call_field_is_refused(self) -> None:
        self.assert_refused("import typing", 'typing.NamedTuple("P", [("<m>", int)])', "typing.NamedTuple(…) field <m>")

    def test_typing_namedtuple_call_fields_keyword_is_refused(self) -> None:
        self.assert_refused(
            "from typing import NamedTuple",
            'NamedTuple("P", fields=(("y", int), ("<m>", int)))',
            "NamedTuple(…) field <m>",
        )

    def test_enum_call_string_is_refused(self) -> None:
        self.assert_refused("import enum", 'enum.Enum("E", "<m> b")', "enum.Enum(…) member <m>")

    def test_enum_call_list_is_refused(self) -> None:
        self.assert_refused("import enum", 'enum.Enum("E", ["<m>"])', "enum.Enum(…) member <m>")

    def test_enum_call_mapping_is_refused(self) -> None:
        self.assert_refused("import enum", 'enum.Enum("E", {"<m>": 1})', "enum.Enum(…) member <m>")

    def test_enum_call_pairs_is_refused(self) -> None:
        self.assert_refused("import enum", 'enum.Enum("E", [("b", 1), ("<m>", 2)])', "enum.Enum(…) member <m>")

    def test_enum_subclass_names_keyword_is_refused(self) -> None:
        self.assert_refused("import enum", 'enum.IntFlag("E", names="b,<m>")', "enum.IntFlag(…) member <m>")

    def test_enum_under_another_name_is_refused(self) -> None:
        self.assert_refused("from enum import Enum as Choice", 'Choice("E", "<m> b")', "Choice(…) member <m>")

    def test_three_argument_type_is_refused(self) -> None:
        self.assert_refused("import enum", 'type("C", (), {"<m>": 1})', "type(…) attribute <m>")

    def test_one_argument_type_is_equal(self) -> None:
        for spelling in ("zq_old", "zq_new"):
            with self.subTest(spelling=spelling):
                source = _built_type_source(spelling, "import enum", "type(enum)")
                self.assertEqual(_member_refusals(source, ("Widget.zq_old", "zq_new")), ([], []))


class DynamicOwnerTest(unittest.TestCase):
    """A member rename with an unresolved ?.m is refused when m is also an attribute of an object built at run
    time (a keyword to a callee outside the repo, a namedtuple field, a getattr-family string)."""

    def test_simple_namespace_keyword_is_refused(self) -> None:
        line = _line_of(NAMESPACE_OWNER, "SimpleNamespace(")
        refused, _ = _member_refusals(NAMESPACE_OWNER, ("Widget.zq_old", "zq_new"))
        self.assertEqual(refused, [_dynamic_refusal("types.SimpleNamespace(zq_old=…)", line)])

    def test_namedtuple_field_is_refused(self) -> None:
        first = _line_of(NAMEDTUPLE_OWNER, '"zq_old y"')
        second = _line_of(NAMEDTUPLE_OWNER, '["zq_old"]')
        refused, _ = _member_refusals(NAMEDTUPLE_OWNER, ("Widget.zq_old", "zq_new"))
        self.assertEqual(
            refused,
            [
                _dynamic_refusal("collections.namedtuple(…) field zq_old", first),
                _dynamic_refusal("namedtuple(…) field zq_old", second),
            ],
        )

    def test_getattr_string_is_refused(self) -> None:
        line = _line_of(GETATTR_OWNER, "getattr(")
        refused, _ = _member_refusals(GETATTR_OWNER, ("Widget.zq_old", "zq_new"))
        self.assertEqual(refused, [_dynamic_refusal('getattr(…, "zq_old")', line)])

    def test_unresolved_access_without_dynamic_owner_is_equal(self) -> None:
        source = (
            "class Widget:\n    def __init__(self) -> None:\n        self.zq_old = 1\n\n\n"
            "def flag(o):\n    return o.zq_old\n"
        )
        self.assertEqual(_member_refusals(source, ("Widget.zq_old", "zq_new")), ([], []))

    def test_new_spelling_owned_at_run_time_is_refused(self) -> None:
        line = _line_of(NEW_SPELLING_OWNER, "SimpleNamespace(")
        refused, _ = _member_refusals(NEW_SPELLING_OWNER, ("Widget.zq_old", "zq_new"))
        self.assertEqual(refused, [_new_dynamic_refusal("types.SimpleNamespace(zq_new=…)", line)])

    def test_new_spelling_owned_at_run_time_without_unresolved_access_is_equal(self) -> None:
        source = NEW_SPELLING_OWNER.replace("return o.zq_new", "return o.zq_other")
        self.assertEqual(_member_refusals(source, ("Widget.zq_old", "zq_new")), ([], []))

    def test_unresolved_new_spelling_without_run_time_owner_is_left_to_the_scope_rules(self) -> None:
        source = NEW_SPELLING_OWNER.replace("SimpleNamespace(zq_new=2)", "SimpleNamespace(zq_other=2)")
        self.assertEqual(_member_refusals(source, ("Widget.zq_old", "zq_new")), ([], []))


REPO = pathlib.Path(__file__).resolve().parents[3]
WORK = "gate/pkg/work.py"
USE = "gate/pkg/use.py"
MAIN = "gate/pkg/main.py"

# Each shape keeps the old name through a receiver the proof cannot type;
# the file it is in, and the 1-based line of its `.{old}`.
UNTYPED_RECEIVERS = {
    "assigned name": (
        {USE: "from gate.pkg import work\n\nm = work\n\n\ndef go():\n    return m.{old}()\n"},
        USE,
        7,
    ),
    "self attribute": (
        {
            USE: "from gate.pkg import work\n\n\nclass Holder:\n    def __init__(self):\n        self.m = work\n\n"
            "    def go(self):\n        return self.m.{old}()\n"
        },
        USE,
        9,
    ),
    "sys.modules": (
        {USE: 'import sys\n\n\ndef go():\n    return sys.modules["gate.pkg.work"].{old}()\n'},
        USE,
        5,
    ),
    "import_module": (
        {USE: 'import importlib\n\n\ndef go():\n    return importlib.import_module("gate.pkg.work").{old}()\n'},
        USE,
        5,
    ),
    "module parameter": (
        {
            USE: "def go(module):\n    return module.{old}()\n",
            MAIN: "from gate.pkg import use, work\n\n\ndef start():\n    return use.go(work)\n",
        },
        USE,
        2,
    ),
    "list element": (
        {USE: "from gate.pkg import work\n\n\ndef go():\n    return [work][0].{old}()\n"},
        USE,
        5,
    ),
}

# A module-level function and a class of WORK, each with the source before and after its rename.
RENAMED_OBJECTS = {
    "function": ("run_row", "start_row", "def {name}():\n    return 1\n"),
    "class": ("Row", "Record", "class {name}:\n    pass\n"),
}


def _compare(before: dict[str, str], after: dict[str, str], *entries: tuple[str, str, str]) -> renamecheck.Verdict:
    """renamecheck.compare over in-memory modules, changed = every path that differs."""
    rmap = rename_map.load_map(
        "test",
        (
            '{"schema":1,"commit":"refactor: names","py":['
            + ",".join(f'{{"module":"{m}","object":"{o}","to":"{t}"}}' for m, o, t in entries)
            + "]}"
        ).encode(),
    )
    changed = frozenset(p for p in before.keys() | after.keys() if before.get(p) != after.get(p))
    return renamecheck.compare(before, after, rmap, changed)


def _untyped_refusal(key: str, old: str, path: str, line: int) -> str:
    """The untyped-receiver refusal's text, written by hand."""
    return f"py[0]: {key}: x.{old} at {path}:{line} has a receiver the proof cannot type; it may be this object"


class UntypedReceiverTest(unittest.TestCase):
    """A renamed module-level function or class is refused while any x.<old> with an untyped receiver exists."""

    def test_old_name_left_on_an_untyped_receiver_is_refused(self) -> None:
        for kind, (old, new, shape) in RENAMED_OBJECTS.items():
            for receiver, (uses, path, line) in UNTYPED_RECEIVERS.items():
                with self.subTest(kind=kind, receiver=receiver):
                    left = {p: s.format(old=old) for p, s in uses.items()}
                    before = {WORK: shape.format(name=old), **left}
                    after = {WORK: shape.format(name=new), **left}
                    verdict = _compare(before, after, ("gate.pkg.work", old, new))
                    self.assertEqual(verdict.refused, (_untyped_refusal(f"gate.pkg.work:{old}", old, path, line),))

    def test_new_name_on_an_untyped_receiver_is_refused(self) -> None:
        # An untyped x.<new> may start to resolve to the renamed object
        receiver, (uses, path, line) = next(iter(UNTYPED_RECEIVERS.items()))
        for kind, (old, new, shape) in RENAMED_OBJECTS.items():
            with self.subTest(kind=kind, receiver=receiver):
                waiting = {p: s.format(old=new) for p, s in uses.items()}
                before = {WORK: shape.format(name=old), **waiting}
                after = {WORK: shape.format(name=new), **waiting}
                verdict = _compare(before, after, ("gate.pkg.work", old, new))
                refusal = (
                    f"py[0]: gate.pkg.work:{old}: x.{new} at {path}:{line} has a receiver the proof cannot type; after "
                    "the rename it may be this object"
                )
                self.assertEqual(verdict.refused, (refusal,))

    def test_rename_with_no_untyped_old_attribute_is_equal(self) -> None:
        for kind, (old, new, shape) in RENAMED_OBJECTS.items():
            with self.subTest(kind=kind):
                before = {WORK: shape.format(name=old) + f"\n\ndef go():\n    return {old}()\n"}
                after = {WORK: shape.format(name=new) + f"\n\ndef go():\n    return {new}()\n"}
                verdict = _compare(before, after, ("gate.pkg.work", old, new))
                self.assertEqual((verdict.refused, verdict.differ, verdict.renamed), ((), (), 1))

    def test_typed_module_attribute_is_equal(self) -> None:
        use = "from gate.pkg import work\n\n\ndef go():\n    return work.{old}()\n"
        for kind, (old, new, shape) in RENAMED_OBJECTS.items():
            with self.subTest(kind=kind):
                before = {WORK: shape.format(name=old), USE: use.format(old=old)}
                after = {WORK: shape.format(name=new), USE: use.format(old=new)}
                verdict = _compare(before, after, ("gate.pkg.work", old, new))
                self.assertEqual((verdict.refused, verdict.differ, verdict.renamed), ((), (), 1))

    def test_typed_class_attribute_of_the_spelling_is_equal(self) -> None:
        use = "class Box:\n    def run_row(self):\n        return 2\n\n\ndef go():\n    return Box.run_row\n"
        before = {WORK: "def run_row():\n    return 1\n", USE: use}
        after = {WORK: "def start_row():\n    return 1\n", USE: use}
        verdict = _compare(before, after, ("gate.pkg.work", "run_row", "start_row"))
        self.assertEqual((verdict.refused, verdict.differ, verdict.renamed), ((), (), 1))

    def test_parameter_and_local_renames_ignore_untyped_attributes(self) -> None:
        other = "def poke(o):\n    return o.row + o.total\n"
        work = "def go(row):\n    total = row\n    return total\n"
        for entry, renamed in (("go#row", work.replace("row", "record")), ("go#total", work.replace("total", "count"))):
            with self.subTest(entry=entry):
                new = entry.partition("#")[2]
                to = "record" if new == "row" else "count"
                verdict = _compare({WORK: work, USE: other}, {WORK: renamed, USE: other}, ("gate.pkg.work", entry, to))
                self.assertEqual((verdict.refused, verdict.differ, verdict.renamed), ((), (), 1))

    def test_member_rename_is_left_to_the_member_rules(self) -> None:
        work = "class Row:\n    def run_row(self):\n        return 1\n"
        other = "def poke(o):\n    return o.run_row()\n"
        after = {WORK: work.replace("run_row", "start_row"), USE: other.replace("run_row", "start_row")}
        verdict = _compare({WORK: work, USE: other}, after, ("gate.pkg.work", "Row.run_row", "start_row"))
        self.assertEqual((verdict.refused, verdict.differ, verdict.renamed), ((), (), 1))


class StdlibImportTest(unittest.TestCase):
    """A lookup imports the standard-library modules the tree names; a module whose import runs code
    (a __main__ module, IDLE, turtledemo, the regression tests, the two jokes) is never imported - unittest.__main__
    would run discovery and exit, idlelib.idle would open IDLE. Both lookups read one list."""

    RUNS_CODE = (
        "unittest.__main__",
        "json.__main__",
        "idlelib",
        "idlelib.idle",
        "turtledemo.__main__",
        "test.autotest",
        "antigravity",
        "this",
        "turtle",
    )

    def test_a_module_whose_import_runs_code_is_never_imported(self) -> None:
        for name in self.RUNS_CODE:
            with self.subTest(name=name), mock.patch.object(importlib, "import_module") as imported:
                self.assertIsNone(rename_repo.stdlib_module(name))
                self.assertIsNone(rename_lookups._stdlib_object(name + ".Thing"))
                self.assertEqual(imported.call_args_list, [])

    def test_a_plain_module_is_still_read(self) -> None:
        self.assertIsNotNone(rename_repo.stdlib_module("threading"))
        self.assertIsNotNone(rename_lookups._stdlib_object("threading.Thread"))

    def test_an_import_runs_in_an_empty_directory_with_its_output_captured(self) -> None:
        """A module not on the list that reads its working directory or prints at import acts on neither the
        repo nor the proof's output; the working directory and the streams are restored after the lookup."""
        seen: list[str] = []

        class Planted(importlib.abc.MetaPathFinder, importlib.abc.Loader):
            def find_spec(
                self, name: str, path: object, target: object = None
            ) -> importlib.machinery.ModuleSpec | None:
                return importlib.util.spec_from_loader(name, self) if name == "zz_planted_cfg" else None

            def create_module(self, spec: importlib.machinery.ModuleSpec) -> None:
                return None

            def exec_module(self, module: object) -> None:
                seen.append(os.getcwd())
                seen.append(str(sorted(os.listdir("."))))
                print("Bad line in config-file zz.cfg:")
                print("bad line", file=sys.stderr)

        home, stdout, stderr = os.getcwd(), sys.stdout, sys.stderr
        sys.meta_path.insert(0, Planted())
        self.addCleanup(sys.modules.pop, "zz_planted_cfg", None)
        self.addCleanup(sys.meta_path.pop, 0)
        printed, warned = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(printed), contextlib.redirect_stderr(warned):
            module = rename_scopes.import_isolated("zz_planted_cfg")
            self.assertIs(sys.stdout, printed)
            self.assertIs(sys.stderr, warned)
        self.assertEqual(module.__name__, "zz_planted_cfg")
        self.assertEqual(len(seen), 2, "the planted module ran")
        self.assertNotEqual(seen[0], home)
        self.assertEqual(seen[1], "[]")
        self.assertEqual((printed.getvalue(), warned.getvalue()), ("", ""))
        self.assertEqual((os.getcwd(), sys.stdout, sys.stderr), (home, stdout, stderr))

    def test_a_turtle_cfg_in_the_working_directory_prints_nothing_into_the_proof(self) -> None:
        """The plant: turtle.cfg with a bad line in the working directory and a repo class Pen(turtle.Turtle);
        a compare run there prints only its own verdict. The positive witness: a bare import there prints the line."""
        pen = 'import turtle\n\n\nclass Pen(turtle.Turtle):\n    """A pen."""\n\n\ndef draw_pen():\n    return 1\n'
        code = (
            f"import sys; sys.path.insert(0, {str(REPO)!r})\n"
            "from gate.bench import rename_map, renamecheck\n"
            f"before = {{'gate/zz/pen.py': {pen!r}}}\n"
            "after = {'gate/zz/pen.py': before['gate/zz/pen.py'].replace('draw_pen', 'draw_line')}\n"
            'rmap = rename_map.load_map(\'test\', b\'{"schema":1,"commit":"refactor: names","py":'
            '[{"module":"gate.zz.pen","object":"draw_pen","to":"draw_line"}]}\')\n'
            "verdict = renamecheck.compare(before, after, rmap, frozenset(before))\n"
            "print('verdict', len(verdict.refused), len(verdict.differ), verdict.renamed)\n"
        )
        with tempfile.TemporaryDirectory() as work:
            pathlib.Path(work, "turtle.cfg").write_text("bad line no equals\n", encoding="utf-8")
            witness = subprocess.run(
                [sys.executable, "-I", "-B", "-c", "import turtle"],
                cwd=work,
                capture_output=True,
                text=True,
                timeout=60,
                check=False,
            )
            self.assertIn("Bad line in config-file turtle.cfg:", witness.stdout)
            result = subprocess.run(
                [sys.executable, "-I", "-B", "-c", code],
                cwd=work,
                capture_output=True,
                text=True,
                timeout=120,
                check=False,
            )
        self.assertEqual((result.returncode, result.stdout, result.stderr), (0, "verdict 0 0 1\n", ""))


class UnreadFormsTest(unittest.TestCase):
    """Ground rule 13a: member_refusals walks the tree for members built at run time only
    when a class-member entry needs them, and at most once per call."""

    def test_a_map_without_a_class_member_never_walks_for_them(self) -> None:
        with mock.patch.object(rename_escapes, "unread_forms", wraps=rename_escapes.unread_forms) as walked:
            _member_refusals(SINK, ("Sink.emit#line", "text"), ("forward", "relay"))
        self.assertEqual(walked.call_count, 0)

    def test_two_class_members_walk_for_them_once(self) -> None:
        with mock.patch.object(rename_escapes, "unread_forms", wraps=rename_escapes.unread_forms) as walked:
            _member_refusals(HIERARCHY, ("Base.LIMIT", "CAP"), ("Child.size", "measure"))
        self.assertEqual(walked.call_count, 1)
