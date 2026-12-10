"""The Python proof's escapes: a parameter or record field whose function, bound method or class is a value is refused,
and so is a member rename while the tree builds members at run time in a form the proof cannot read. Every expected line
is written by hand from the rule's text."""

import json
import pathlib
import unittest

from gate.bench import rename_escapes, rename_map, rename_repo, rename_scopes, renamecheck

REC = "pkg/rec.py"
USE = "pkg/use.py"
REGISTER = "CALLS = []\n\n\ndef add(f):\n    CALLS.append(f)\n    return f\n"
RUN = "def run(<p>=0):\n    return <p>\n"
CB = "\ndef call(m):\n    cb = m.run\n    return cb(1)\n"
CALLBACK = "def call(cb):\n    return cb(zq_p=1)\n"


def _verdict(
    before: dict[str, str], after: dict[str, str], target: str, to: str
) -> tuple[tuple[str, ...], tuple[str, ...]]:
    """compare()'s refusals and differences of a map renaming pkg.rec's target to to."""
    rmap = rename_map.load_map(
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
    """A parameter whose function is decorated, whose bound method is a value, or whose class is a value."""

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


class IndirectCallTest(unittest.TestCase):
    """A keyword reaching the function through its name as a string, its module as a value or its cls."""

    def assert_refused(self, files: dict[str, str], target: str, function: str, shape: str, line: int) -> None:
        self.assertEqual(_kept(files, target), (_escape(target, function, shape, USE, line), ()))

    def test_getattr_of_the_name_is_refused(self) -> None:
        for holder, target in (
            ("class Rec:\n    def run(self, <p>=0):\n        return <p>\n", "Rec.run"),
            (RUN, "run"),
        ):
            with self.subTest(target=target):
                files = {REC: holder, USE: 'def call(r):\n    return getattr(r, "run")(zq_p=1)\n'}
                self.assert_refused(files, f"{target}#zq_p", target, "getattr(r, 'run')", 2)

    def test_getattr_of_a_computed_name_called_with_the_keyword_is_refused(self) -> None:
        files = {REC: RUN, USE: "def call(r, name):\n    return getattr(r, name)(zq_p=1)\n"}
        self.assert_refused(files, "run#zq_p", "run", "getattr(r, name)", 2)

    def test_methodcaller_of_the_name_is_refused(self) -> None:
        files = {REC: RUN, USE: 'import operator\n\nCALL = operator.methodcaller("run", zq_p=1)\n'}
        self.assert_refused(files, "run#zq_p", "run", "operator.methodcaller('run', zq_p=1)", 3)

    def test_attrgetter_of_the_name_is_refused(self) -> None:
        files = {REC: RUN, USE: 'from operator import attrgetter as get\n\nFOUND = get("run")\n'}
        self.assert_refused(files, "run#zq_p", "run", "get('run')", 3)

    def test_other_names_and_keywords_are_equal(self) -> None:
        files = {
            REC: RUN,
            USE: (
                "import operator\n\n\ndef call(r, name):\n"
                '    return getattr(r, "other")(zq_p=1), getattr(r, name)(zq_o=1), r.other(zq_p=1), r.run(zq_o=1)\n\n\n'
                'CALL = operator.methodcaller("run", zq_o=1), operator.methodcaller("other", zq_p=1)\n'
                'FOUND = operator.attrgetter("other")\n'
            ),
        }
        self.assertEqual(_kept(files, "run#zq_p"), ((), ()))

    def test_name_reader_used_as_a_value_is_refused(self) -> None:
        for imports, value in (
            ("import operator", "operator.methodcaller"),
            ("import operator", "operator.attrgetter"),
            ("import operator", "getattr"),
        ):
            with self.subTest(value=value):
                files = {REC: RUN, USE: f"{imports}\n\nREAD = {value}\n"}
                self.assert_refused(files, "run#zq_p", "run", f"{value} used as a value", 3)

    def test_class_named_as_a_string_is_refused(self) -> None:
        init = "class Rec:\n    def __init__(self, <p>=0):\n        self.x = <p>\n"
        field = "import dataclasses\n\n\n@dataclasses.dataclass\nclass Rec:\n    <p>: int = 0\n"
        call = "operator.methodcaller('Rec', zq_p=1)"
        for text, target, function, shape in (
            (init, "Rec.__init__#zq_p", "Rec.__init__", call),
            (field, "Rec.zq_p", "Rec", call),
            (init, "Rec.__init__#zq_p", "Rec.__init__", "getattr(operator, 'Rec')"),
            (field, "Rec.zq_p", "Rec", "getattr(operator, 'Rec')"),
        ):
            with self.subTest(target=target, shape=shape):
                files = {REC: text, USE: f"import operator\n\nCALL = {shape}\n"}
                self.assert_refused(files, target, function, shape, 3)

    def test_class_called_on_an_untyped_object_is_refused_for_its_init_parameter(self) -> None:
        files = {
            REC: "class Rec:\n    def __init__(self, <p>=0):\n        self.x = <p>\n",
            USE: "def call(m):\n    return m.Rec(zq_p=1)\n",
        }
        self.assert_refused(files, "Rec.__init__#zq_p", "Rec.__init__", "the call m.Rec(…)", 2)

    def test_module_s_dict_is_refused(self) -> None:
        files = {REC: RUN, USE: 'import pkg.rec\n\nFOUND = pkg.rec.__dict__["run"](zq_p=1)\n'}
        self.assert_refused(files, "run#zq_p", "run", "the module pkg.rec used as a value", 3)

    def test_module_function_called_on_an_untyped_object_is_refused(self) -> None:
        for arguments in ("zq_p=1", "**k"):
            with self.subTest(arguments=arguments):
                files = {REC: RUN, USE: f"def call(m, k):\n    return m.run({arguments})\n"}
                self.assert_refused(files, "run#zq_p", "run", "the call m.run(…)", 2)

    def test_module_used_as_a_value_is_refused(self) -> None:
        for imports, value in (
            ("import pkg.rec", "pkg.rec"),
            ("from pkg import rec", "rec"),
            ("import pkg.rec as r", "r"),
            ("import pkg.rec", "pkg"),
        ):
            with self.subTest(imports=imports, value=value):
                files = {REC: RUN, "pkg/__init__.py": "", USE: f"{imports}\n\n{CB}\n\nFOUND = call({value})\n"}
                self.assert_refused(files, "run#zq_p", "run", f"the module {value} used as a value", 9)

    def test_module_used_as_a_value_is_refused_for_a_re_exported_function(self) -> None:
        files = {
            REC: RUN,
            "pkg/api.py": "from pkg.rec import run\n",
            USE: f"import pkg.api\n\n{CB}\n\nFOUND = call(pkg.api)\n",
        }
        self.assert_refused(files, "run#zq_p", "run", "the module pkg.api used as a value", 9)

    def test_module_used_as_a_value_is_refused_for_its_class_s_parameter_and_field(self) -> None:
        for text, target, function in (
            ("class Rec:\n    def __init__(self, <p>=0):\n        self.x = <p>\n", "Rec.__init__#zq_p", "Rec.__init__"),
            ("import dataclasses\n\n\n@dataclasses.dataclass\nclass Rec:\n    <p>: int = 0\n", "Rec.zq_p", "Rec"),
        ):
            with self.subTest(target=target):
                files = {REC: text, USE: f"import pkg.rec\n\n{CB}\n\nFOUND = call(pkg.rec)\n"}
                self.assert_refused(files, target, function, "the module pkg.rec used as a value", 9)

    def test_module_used_by_attribute_only_is_equal(self) -> None:
        files = {
            REC: RUN,
            USE: (
                "from unittest import mock\n\nimport pkg.other\nimport pkg.rec\n\n"
                'FOUND = pkg.rec.run(<p>=1), hasattr(pkg.rec, "run"), call(pkg.other)\n'
                'PATCH = mock.patch.object(pkg.rec, "LIMIT", 1)\n\n\ndef call(m):\n    return m\n'
            ),
            "pkg/other.py": "LIMIT = 1\n",
        }
        self.assertEqual(_kept(files, "run#zq_p"), ((), ()))

    def test_returned_cls_is_refused(self) -> None:
        for text, target, function, line in (
            (
                "class Rec:\n    def __init__(self, <p>=0):\n        self.x = <p>\n\n    @classmethod\n"
                "    def kind(cls):\n        return cls\n",
                "Rec.__init__#zq_p",
                "Rec.__init__",
                7,
            ),
            (
                "import dataclasses\n\n\n@dataclasses.dataclass\nclass Rec:\n    <p>: int = 0\n\n    @classmethod\n"
                "    def kind(cls):\n        return cls\n",
                "Rec.zq_p",
                "Rec",
                10,
            ),
        ):
            with self.subTest(target=target):
                files = {REC: text, USE: "def call(k):\n    return k.kind()\n"}
                self.assertEqual(
                    _kept(files, target),
                    ((_escape(target, function, "the class cls used as a value", REC, line)[0],), ()),
                )

    def test_cls_only_called_and_passed_to_new_is_equal(self) -> None:
        files = {
            REC: (
                "class Rec:\n    def __init__(self, <p>=0):\n        self.x = <p>\n\n    @classmethod\n"
                "    def make(cls):\n        return cls(1)\n\n    def __new__(cls, *a):\n"
                "        return object.__new__(cls)\n\n    def own(self):\n        return self\n"
            )
        }
        self.assertEqual(_kept(files, "Rec.__init__#zq_p"), ((), ()))


WIDGET = "class Widget:\n    def __init__(self) -> None:\n        self.<p> = 1\n"


class UnreadFormTest(unittest.TestCase):
    """A call that builds a class's attributes or members where the proof cannot read their names."""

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

    def test_aliased_builder_class_is_refused(self) -> None:
        for imports, value in (("import enum", "enum.Enum"), ("import abc", "abc.ABCMeta"), ("import types", "type")):
            with self.subTest(value=value):
                self.assert_unread(f"{imports}\n\nE = {value}\n", f"{value} used as a value", 3)

    def test_aliased_repo_enum_is_refused(self) -> None:
        self.assert_unread(
            "import enum\n\n\nclass Base(enum.Enum):\n    pass\n\n\nE = Base\n", "Base used as a value", 8
        )

    def test_type_new_is_refused(self) -> None:
        self.assert_unread('def build(m):\n    return type.__new__(m, "C", (), {"a": 1})\n', "type.__new__(…)", 2)

    def test_super_new_of_a_metaclass_is_refused(self) -> None:
        self.assert_unread(
            "class Meta(type):\n    def __new__(m, n, b, ns):\n        return super().__new__(m, n, b, ns)\n",
            "super().__new__(…)",
            3,
        )

    def test_namespace_built_from_a_mapping_is_refused(self) -> None:
        for imports, callee in (
            ("import types", "types.SimpleNamespace"),
            ("import argparse", "argparse.Namespace"),
            ("from unittest import mock", "mock.Mock"),
        ):
            with self.subTest(callee=callee):
                self.assert_unread(f"{imports}\n\nD = {{'a': 1}}\nC = {callee}(**D)\n", f"{callee}(…)", 4)

    def test_namespace_built_from_a_positional_mapping_is_refused(self) -> None:
        self.assert_unread(
            "import types\n\nD = {'a': 1}\nC = types.SimpleNamespace(D)\n", "types.SimpleNamespace(…)", 4
        )

    def test_namespace_class_used_as_a_value_is_refused(self) -> None:
        self.assert_unread("import types\n\nB = types.SimpleNamespace\n", "types.SimpleNamespace used as a value", 3)

    def test_mapping_passed_to_an_unresolved_builder_is_refused(self) -> None:
        for text, callee, line in (
            ("def call(build, d):\n    return build(**d)\n", "build", 2),
            ("def call(o, d):\n    return o.update(**d)\n", "o.update", 2),
            (
                "class Maker:\n    def __init__(self, build):\n        self.build = build\n\n"
                "    def call(self, d):\n        return self.build(**d)\n",
                "self.build",
                6,
            ),
            (
                "def call(o, d, z):\n    env = {}\n    if z:\n        env = o\n    return env.update(**d)\n",
                "env.update",
                5,
            ),
            ("def call(env, d):\n    if not env:\n        env = {}\n    return env.update(**d)\n", "env.update", 4),
        ):
            with self.subTest(callee=callee, line=line):
                self.assert_unread(text, f"{callee}(…)", line)

    def test_literal_mapping_spelling_the_new_name_is_refused(self) -> None:
        for callee, imports in (("types.SimpleNamespace", "import types"), ("build", "build = [].pop")):
            with self.subTest(callee=callee):
                self.assertEqual(
                    self.built(f"{imports}\n\n\ndef call(o):\n    return o.zq_q, {callee}(**{{'zq_q': 1}})\n"),
                    (
                        (
                            f"py[0]: pkg.rec:Widget.zq_p: an unresolved ?.zq_q may belong to {callee}(zq_q=…) "
                            f"({USE}:5) and could reach pkg.rec:Widget.zq_q after the rename",
                        ),
                        (),
                    ),
                )

    def test_mapping_passed_to_a_string_s_format_is_read(self) -> None:
        # str.format and str.format_map build a string from the mapping's keys, never a member: on a string literal
        # (implicitly joined parts too) or on a module-level name one assignment binds to one
        self.assertEqual(
            self.built(
                'SHAPE = (\n    "def {a}():\\n"\n    "    return {b}\\n"\n)\nTAGGED: str = "{a}"\n'
                'NAMES = {"a": "a", "b": "b"}\n\n\n'
                "def gen(**names):\n    spelled = NAMES | names\n    uses = {'c': names.get('c', 'c')}\n"
                "    return SHAPE.format(**spelled, **uses)\n\n\n"
                "def scope(**names):\n    return SHAPE.format(**(NAMES | names)), SHAPE.format_map(**names)\n\n\n"
                "def literal(d):\n    return '{a}'.format(**d), ('{a}' '{b}').format_map(**d), TAGGED.format(**d)\n"
            ),
            ((), ()),
        )

    def test_the_fixround_module_s_format_shapes_are_read(self) -> None:
        # test_renamecheck_fixround.py builds its source fixtures by GEN_SHAPE.format(**spelled, **uses) and
        # SCOPE_SHAPE.format(**(SCOPE_NAMES | names)); either one read as unread refused every member rename
        path = "gate/bench/tests/test_renamecheck_fixround.py"
        text = (pathlib.Path(rename_escapes.__file__).parent / "tests" / "test_renamecheck_fixround.py").read_text(
            encoding="utf-8"
        )
        self.assertIn("GEN_SHAPE.format(**spelled, **uses)", text)
        self.assertIn("SCOPE_SHAPE.format(**(SCOPE_NAMES | names))", text)
        repo = rename_repo.Repo(rename_scopes.index_modules({path: text}))
        self.assertEqual(rename_escapes.unread_forms(repo), [])

    def test_mapping_passed_to_format_on_anything_but_a_string_constant_is_refused(self) -> None:
        for text, callee, line in (
            ("def call(obj, d):\n    return obj.format(**d)\n", "obj.format", 2),
            ("def call(d):\n    shape = '{a}'\n    return shape.format(**d)\n", "shape.format", 3),
            ("SHAPE = '{a}'\nSHAPE = '{b}'\n\n\ndef call(d):\n    return SHAPE.format(**d)\n", "SHAPE.format", 6),
            ("SHAPE = 3\n\n\ndef call(d):\n    return SHAPE.format(**d)\n", "SHAPE.format", 5),
            ("SHAPE = '{a}'\nSHAPE += '{b}'\n\n\ndef call(d):\n    return SHAPE.format(**d)\n", "SHAPE.format", 6),
            (
                "SHAPE = '{a}'\n\n\ndef reset(make):\n    global SHAPE\n    SHAPE = make()\n\n\n"
                "def call(d):\n    return SHAPE.format(**d)\n",
                "SHAPE.format",
                10,
            ),
            (
                "SHAPE = '{a}'\n\n\ndef SHAPE():\n    pass\n\n\ndef call(d):\n    return SHAPE.format(**d)\n",
                "SHAPE.format",
                9,
            ),
            ("def call(p, d):\n    return f'{p}'.format(**d)\n", "f'{p}'.format", 2),
            ("SHAPE = '{a}'\n\n\ndef call(d):\n    return SHAPE.replace(**d)\n", "SHAPE.replace", 5),
        ):
            with self.subTest(callee=callee, line=line):
                self.assert_unread(text, f"{callee}(…)", line)

    def test_format_of_a_string_another_module_rebinds_is_refused(self) -> None:
        use = "SHAPE = '{a}'\n\n\ndef call(d):\n    return SHAPE.format(**d)\n"
        expected = (
            f"py[0]: pkg.rec:Widget.zq_p: the tree builds members at run time at {USE}:5 (SHAPE.format(…)); the proof "
            "cannot read their names"
        )
        self.assertEqual(
            _kept({REC: WIDGET, USE: use, "pkg/other.py": "from pkg import use\n\nuse.SHAPE = 1\n"}, "Widget.zq_p"),
            ((expected,), ()),
        )

    def test_member_builders_beside_a_string_s_format_are_refused(self) -> None:
        text = (
            "import types\n\nSHAPE = '{a}'\n\n\n"
            "def call(o, d, ns):\n"
            "    o.__dict__.update(**d)\n"
            "    return SHAPE.format(**d), types.SimpleNamespace(**d), type(SHAPE.format(**d), (), ns)\n"
        )
        expected = tuple(
            f"py[0]: pkg.rec:Widget.zq_p: the tree builds members at run time at {USE}:{line} ({form}); the proof "
            "cannot read their names"
            for line, form in ((7, "o.__dict__.update(…)"), (8, "type(…)"), (8, "types.SimpleNamespace(…)"))
        )
        self.assertEqual(self.built(text), (expected, ()))

    def test_mapping_passed_to_a_dict_s_method_is_equal(self) -> None:
        for value in ("{}", '{"b": 2}', "{k: d[k] for k in d}", "dict(d)"):
            with self.subTest(value=value):
                self.assertEqual(
                    self.built(
                        f"def call(d):\n    env = {value}\n    env.update(a=1, **d)\n    return env\n\n\n"
                        "def other(env):\n    return env\n"
                    ),
                    ((), ()),
                )

    def test_object_hook_is_refused(self) -> None:
        self.assert_unread(
            "import json\n\n\ndef call(text, hook):\n    return json.loads(text, object_hook=hook)\n",
            "json.loads(…)",
            5,
        )

    def test_names_in_a_set_or_comprehension_are_refused(self) -> None:
        for names in ('{"a"}', '[n for n in "ab"]', 'frozenset(("a",))'):
            with self.subTest(names=names):
                self.assert_unread(
                    f'import collections\n\nC = collections.namedtuple("C", {names})\n', "collections.namedtuple(…)", 3
                )

    def test_read_mappings_and_typed_builders_are_equal(self) -> None:
        self.assertEqual(
            self.built(
                "import abc\nimport enum\nimport json\nimport types\n\n\nclass Base(metaclass=abc.ABCMeta):\n"
                "    def __new__(cls, *a):\n        return super().__new__(cls)\n\n\n"
                "class Colour(enum.Enum):\n    RED = 1\n\n\n"
                "def forward(build, *a, **k):\n    return build(*a, **k), build(**{'a': 1}), dict(**k)\n\n\n"
                "def call(text, x, d):\n"
                "    return json.loads(text), types.SimpleNamespace(a=1), type(x), isinstance(x, type), list(Colour)\n"
            ),
            ((), ()),
        )

    def test_the_proof_s_own_modules_hold_no_unread_form(self) -> None:
        # The proof is part of the tree it scans: one unread form in its own code refuses every member rename
        # (a builtin class held as a value is one, so rename_printed.py holds the builtin classes it needs by name).
        bench = pathlib.Path(rename_escapes.__file__).parent
        sources = {
            f"gate/bench/{module.name}": module.read_text(encoding="utf-8")
            for module in sorted(bench.glob("rename*.py"))
        }
        self.assertGreater(len(sources), 10)
        repo = rename_repo.Repo(rename_scopes.index_modules(sources))
        self.assertEqual(rename_escapes.unread_forms(repo), [])
