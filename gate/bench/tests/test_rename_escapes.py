"""The Python proof's escapes (S1.1c-12 fix round, P-PARAM and P-FORMS): a parameter or record field whose function,
bound method or class is a value is refused, and so is a member rename while the tree builds members at run time in a
form the proof cannot read. Every expected line is written by hand from the rule's text."""

import json
import pathlib
import unittest

from gate.bench import rename_escapes, rename_members, renamecheck

REC = "pkg/rec.py"
USE = "pkg/use.py"
REGISTER = "CALLS = []\n\n\ndef add(f):\n    CALLS.append(f)\n    return f\n"
CALLBACK = "def call(cb):\n    return cb(zq_p=1)\n"


def _verdict(
    before: dict[str, str], after: dict[str, str], target: str, to: str
) -> tuple[tuple[str, ...], tuple[str, ...]]:
    """compare()'s refusals and differences of a map renaming pkg.rec's target to to."""
    rmap = renamecheck.load_map(
        "test",
        json.dumps(
            {"schema": 1, "commit": "refactor: names", "py": [{"module": "pkg.rec", "object": target, "to": to}]}
        ).encode(),
    )
    changed = frozenset(p for p in before if before[p] != after[p])
    verdict = renamecheck.compare(before, after, rmap, changed)
    return verdict.refused, verdict.differ


def _kept(files: dict[str, str], target: str) -> tuple[tuple[str, ...], tuple[str, ...]]:
    """The verdict on renaming a parameter or field zq_p to zq_q where <p> marks the renamed spellings and every other
    zq_p is left unchanged."""
    before = {path: text.replace("<p>", "zq_p") for path, text in files.items()}
    after = {path: text.replace("<p>", "zq_q") for path, text in files.items()}
    return _verdict(before, after, target, "zq_q")


def _escape(target: str, function: str, shape: str, path: str, line: int) -> tuple[str, ...]:
    return (
        f"py[0]: pkg.rec:{target}: a keyword to pkg.rec:{function} may reach it through {shape} ({path}:{line}); the "
        "proof cannot type it",
    )


class ParameterEscapeTest(unittest.TestCase):
    """P-PARAM: a parameter whose function is decorated, whose bound method is a value, or whose class is a value."""

    def test_decorated_function_is_refused(self) -> None:
        files = {
            REC: "from pkg.reg import add\n\n\n@add\ndef run(<p>=0):\n    return <p>\n",
            "pkg/reg.py": REGISTER,
            USE: CALLBACK,
        }
        self.assertEqual(_kept(files, "run#zq_p"), (_escape("run#zq_p", "run", "the decorator add", REC, 4), ()))

    def test_bound_method_used_as_a_value_is_refused(self) -> None:
        files = {
            REC: "class Rec:\n    def run(self, <p>=0):\n        return <p>\n",
            USE: "def call(r):\n    cb = r.run\n    return cb(zq_p=1)\n",
        }
        self.assertEqual(
            _kept(files, "Rec.run#zq_p"),
            (_escape("Rec.run#zq_p", "Rec.run", "the bound method r.run used as a value", USE, 2), ()),
        )

    def test_bound_method_of_a_subclass_used_as_a_value_is_refused(self) -> None:
        files = {
            REC: (
                "class Rec:\n    def run(self, <p>=0):\n        return <p>\n\n\n"
                "class Sub(Rec):\n    def run(self, zq_p=0):\n        return zq_p\n\n    def bound(self):\n"
                "        return self.run\n"
            ),
            USE: CALLBACK,
        }
        self.assertEqual(
            _kept(files, "Rec.run#zq_p"),
            (_escape("Rec.run#zq_p", "Rec.run", "the bound method self.run used as a value", REC, 11), ()),
        )

    def test_class_used_as_a_value_is_refused_for_its_init_parameter(self) -> None:
        files = {
            REC: "class Rec:\n    def __init__(self, <p>=0):\n        self.x = <p>\n\n\nKINDS = [Rec]\n",
            USE: CALLBACK,
        }
        self.assertEqual(
            _kept(files, "Rec.__init__#zq_p"),
            (_escape("Rec.__init__#zq_p", "Rec.__init__", "the class Rec used as a value", REC, 6), ()),
        )

    def test_subclass_used_as_a_value_is_refused_for_its_init_parameter(self) -> None:
        files = {
            REC: ("class Rec:\n    def __init__(self, <p>=0):\n        self.x = <p>\n\n\nclass Sub(Rec):\n    pass\n"),
            USE: "import pkg.rec\n\nKINDS = [pkg.rec.Sub]\n",
        }
        self.assertEqual(
            _kept(files, "Rec.__init__#zq_p"),
            (_escape("Rec.__init__#zq_p", "Rec.__init__", "the class pkg.rec.Sub used as a value", USE, 3), ()),
        )

    def test_decorated_class_is_refused_for_its_init_parameter(self) -> None:
        files = {
            REC: (
                "from pkg.reg import add\n\n\n@add\nclass Rec:\n    def __init__(self, <p>=0):\n        self.x = <p>\n"
            ),
            "pkg/reg.py": REGISTER,
            USE: CALLBACK,
        }
        self.assertEqual(
            _kept(files, "Rec.__init__#zq_p"),
            (_escape("Rec.__init__#zq_p", "Rec.__init__", "the decorator add", REC, 4), ()),
        )

    def test_keyword_through_cls_is_refused_for_its_init_parameter(self) -> None:
        for callee in ("cls", "type(cls())", "cls().__class__"):
            with self.subTest(callee=callee):
                files = {
                    REC: (
                        "class Rec:\n    def __init__(self, <p>=0):\n        self.x = <p>\n\n    @classmethod\n"
                        f"    def make(cls):\n        return {callee}(zq_p=1)\n"
                    )
                }
                self.assertEqual(
                    _kept(files, "Rec.__init__#zq_p"),
                    (
                        _escape("Rec.__init__#zq_p", "Rec.__init__", f"the class {callee} used as a value", REC, 7),
                        (),
                    ),
                )

    def test_keyword_through_an_unrelated_class_s_cls_is_equal(self) -> None:
        files = {
            REC: (
                "class Rec:\n    def __init__(self, <p>=0):\n        self.x = <p>\n\n\n"
                "class Other:\n    def __init__(self, zq_p=0):\n        self.y = zq_p\n\n    @classmethod\n"
                "    def make(cls):\n        return cls(zq_p=1)\n"
            )
        }
        self.assertEqual(_kept(files, "Rec.__init__#zq_p"), ((), ()))

    def test_class_used_as_a_value_is_refused_for_its_dataclass_field(self) -> None:
        files = {
            REC: "import dataclasses\n\n\n@dataclasses.dataclass\nclass Rec:\n    <p>: int = 0\n",
            USE: "import functools\n\nfrom pkg.rec import Rec\n\nMAKE = functools.partial(Rec, zq_p=1)\n",
        }
        self.assertEqual(
            _kept(files, "Rec.zq_p"),
            (_escape("Rec.zq_p", "Rec", "the class Rec used as a value", USE, 5), ()),
        )

    def test_function_only_called_by_name_is_equal(self) -> None:
        files = {REC: "def run(<p>=0):\n    return <p>\n", USE: "from pkg.rec import run\n\nFOUND = run(<p>=1)\n"}
        self.assertEqual(_kept(files, "run#zq_p"), ((), ()))

    def test_static_and_class_methods_called_by_name_are_equal(self) -> None:
        for decorator, first in (("staticmethod", ""), ("classmethod", "cls, ")):
            with self.subTest(decorator=decorator):
                files = {
                    REC: (
                        f"class Rec:\n    @{decorator}\n    def run({first}<p>=0):\n        return <p>\n\n\n"
                        "FOUND = Rec.run(<p>=1)\n"
                    )
                }
                self.assertEqual(_kept(files, "Rec.run#zq_p"), ((), ()))

    def test_class_called_annotated_tested_and_subclassed_is_equal(self) -> None:
        files = {
            REC: (
                "class Rec:\n    def __init__(self, <p>=0):\n        self.x = <p>\n\n\nclass Sub(Rec):\n    LIMIT = 3\n"
                "\n\ndef use(r: Rec) -> Rec:\n    found: Rec = Rec(<p>=1)\n    if isinstance(r, (Rec, Sub)):\n"
                "        return found\n    match r:\n        case Rec():\n            return Sub(<p>=Sub.LIMIT)\n"
                "    return r\n"
            )
        }
        self.assertEqual(_kept(files, "Rec.__init__#zq_p"), ((), ()))


WIDGET = "class Widget:\n    def __init__(self) -> None:\n        self.<p> = 1\n"


class UnreadFormTest(unittest.TestCase):
    """P-FORMS: a call that builds a class's attributes or members where the proof cannot read their names."""

    def built(self, text: str) -> tuple[tuple[str, ...], tuple[str, ...]]:
        return _kept({REC: WIDGET, USE: text}, "Widget.zq_p")

    def assert_unread(self, text: str, form: str, line: int) -> None:
        expected = (
            f"py[0]: pkg.rec:Widget.zq_p: the tree builds members at run time at {USE}:{line} ({form}); the proof "
            "cannot read their names"
        )
        self.assertEqual(self.built(text), ((expected,), ()))

    def test_make_dataclass_is_refused(self) -> None:
        self.assert_unread(
            'import dataclasses\n\nC = dataclasses.make_dataclass("C", ["a"])\n', "dataclasses.make_dataclass(…)", 3
        )

    def test_aliased_make_dataclass_is_refused(self) -> None:
        self.assert_unread(
            'from dataclasses import make_dataclass as mk\n\nC = mk(\n    "C",\n    ["a"],\n)\n', "mk(…)", 3
        )

    def test_make_dataclass_used_as_a_value_is_refused(self) -> None:
        self.assert_unread(
            "import dataclasses\n\nBUILD = dataclasses.make_dataclass\n",
            "dataclasses.make_dataclass used as a value",
            3,
        )

    def test_new_class_is_refused(self) -> None:
        self.assert_unread('import types\n\nC = types.new_class("C")\n', "types.new_class(…)", 3)

    def test_functional_call_of_a_repo_enum_is_refused(self) -> None:
        for base in ("enum.Enum", "enum.IntFlag"):
            with self.subTest(base=base):
                self.assert_unread(
                    f'import enum\n\n\nclass Base({base}):\n    pass\n\n\nE = Base("E", "a b")\n', "Base(…)", 8
                )

    def test_functional_call_of_a_repo_enum_through_names_is_refused(self) -> None:
        self.assert_unread(
            'import enum\n\n\nclass Base(enum.Enum):\n    pass\n\n\nE = Base("E", names="a b")\n', "Base(…)", 8
        )

    def test_type_with_a_computed_namespace_is_refused(self) -> None:
        self.assert_unread('NS = {"a": 1}\nC = type("C", (), NS)\n', "type(…)", 2)

    def test_type_with_an_unpacked_namespace_is_refused(self) -> None:
        self.assert_unread('NS = {"a": 1}\nC = type("C", (), {**NS})\n', "type(…)", 2)

    def test_type_with_starred_arguments_is_refused(self) -> None:
        self.assert_unread('NS = ("C", (), {"a": 1})\nC = type(*NS)\n', "type(…)", 2)

    def test_metaclass_call_with_a_computed_namespace_is_refused(self) -> None:
        self.assert_unread('class Meta(type):\n    pass\n\n\nNS = {"a": 1}\nC = Meta("C", (), NS)\n', "Meta(…)", 6)

    def test_standard_metaclass_call_with_a_computed_namespace_is_refused(self) -> None:
        self.assert_unread('import abc\n\nNS = {"a": 1}\nC = abc.ABCMeta("C", (), NS)\n', "abc.ABCMeta(…)", 4)

    def test_type_builder_with_computed_names_is_refused(self) -> None:
        for imports, call in (
            ("import collections", "collections.namedtuple"),
            ("import typing", "typing.NamedTuple"),
            ("import enum", "enum.Enum"),
        ):
            with self.subTest(call=call):
                self.assert_unread(f'{imports}\n\nNAMES = ["a"]\nC = {call}("C", NAMES)\n', f"{call}(…)", 4)

    def test_type_builder_with_a_starred_name_is_refused(self) -> None:
        self.assert_unread('import enum\n\nNAMES = ["a"]\nC = enum.Enum("C", [*NAMES, "b"])\n', "enum.Enum(…)", 4)

    def test_namedtuple_used_as_a_value_is_refused(self) -> None:
        self.assert_unread(
            "from collections import namedtuple\n\nBUILD = namedtuple\n", "namedtuple used as a value", 3
        )

    def test_metaclass_call_with_a_literal_namespace_is_read(self) -> None:
        meta = "class Meta(type):\n    pass\n\n\ndef build(o):\n"
        self.assertEqual(
            self.built(meta + '    return o.zq_q, Meta("C", (), {"zq_q": 1})\n'),
            (
                (
                    f"py[0]: pkg.rec:Widget.zq_p: an unresolved ?.zq_q may belong to Meta(…) attribute zq_q ({USE}:6) "
                    "and could reach pkg.rec:Widget.zq_q after the rename",
                ),
                (),
            ),
        )
        self.assertEqual(self.built(meta + '    return o.zq_q, Meta("C", (), {"other": 1})\n'), ((), ()))

    def test_literal_calls_of_other_names_are_equal(self) -> None:
        self.assertEqual(
            self.built(
                "import collections\nimport enum\nimport typing\n\n"
                'A = collections.namedtuple("A", "a b")\nB = typing.NamedTuple("B", [("a", int)])\n'
                'C = enum.Enum("C", {"a": 1})\nD = type("D", (), {"a": 1})\n'
            ),
            ((), ()),
        )

    def test_one_argument_type_and_enum_lookups_are_equal(self) -> None:
        self.assertEqual(
            self.built(
                'import enum\n\n\nclass Colour(enum.Enum):\n    RED = "red"\n\n\n'
                'KIND = type(Colour)\nFOUND = Colour("red"), Colour["RED"], Colour.RED\n'
            ),
            ((), ()),
        )

    def test_the_rule_s_own_module_holds_no_unread_form(self) -> None:
        source = pathlib.Path(rename_escapes.__file__).read_text(encoding="utf-8")
        repo = rename_members._Repo(renamecheck.index_modules({"gate/bench/rename_escapes.py": source}))
        self.assertEqual(repo.unread_forms, [])
