"""Tests for gate/bench/rename_lookups.py: the Python proof's refusals for exception classes, printed names, computed
lookups, hooks, argparse dests and refused imports (design note §3.6). Every expected message is written by hand."""

import json
import unittest

from gate.bench import rename_lookups, renamecheck

EXCEPTION_MESSAGE = "is an exception class; exception classes are not renamed this sprint"

WORK = "def run_row() -> int:\n    return 0\n\n\ndef check_row() -> int:\n    return 1\n"


def _rename_map(entries: tuple[tuple[str, str, str], ...], literals: tuple[dict[str, object], ...]) -> bytes:
    py = [{"module": m, "object": o, "to": t} for m, o, t in entries]
    return json.dumps({"schema": 1, "commit": "refactor: names", "py": py, "literals": list(literals)}).encode()


class LookupRefusalsTest(unittest.TestCase):
    """Each refusal of §3.6 with its green twin."""

    def refusals(
        self,
        sources: dict[str, str],
        *entries: tuple[str, str, str],
        literals: tuple[dict[str, object], ...] = (),
    ) -> list[str]:
        index = renamecheck.index_modules(sources)
        rmap = renamecheck.load_map("test", _rename_map(entries, literals))
        resolved, refused = renamecheck.resolve_entries(index, rmap)
        self.assertEqual(refused, [])
        self.assertEqual(len(resolved), len(entries))
        return rename_lookups.lookup_refusals(index, rmap, resolved)

    # Exception classes (the owner's strict rule).

    def test_exception_class_rename_is_refused(self) -> None:
        sources = {"pkg/errs.py": "class Failure(RuntimeError):\n    pass\n\n\nclass Broken(Failure):\n    pass\n"}
        got = self.refusals(sources, ("pkg.errs", "Failure", "Fault"), ("pkg.errs", "Broken", "Snapped"))
        self.assertEqual(
            got, [f"py[0]: pkg.errs:Failure {EXCEPTION_MESSAGE}", f"py[1]: pkg.errs:Broken {EXCEPTION_MESSAGE}"]
        )

    def test_non_exception_class_rename_is_equal(self) -> None:
        sources = {
            "pkg/plain.py": "class Plain:\n    pass\n\n\nclass Child(Plain):\n    pass\n",
            "pkg/encode.py": "import json\n\n\nclass Encoder(json.JSONEncoder):\n    pass\n",
        }
        got = self.refusals(sources, ("pkg.plain", "Child", "Kid"), ("pkg.encode", "Encoder", "Writer"))
        self.assertEqual(got, [])

    def test_exception_class_reaching_type_name_print_is_refused(self) -> None:
        sources = {
            "pkg/errs.py": (
                "class Failure(Exception):\n    pass\n\n\ndef report(err: Failure) -> str:\n"
                "    return type(err).__name__\n"
            )
        }
        got = self.refusals(sources, ("pkg.errs", "Failure", "Fault"))
        self.assertEqual(got, [f"py[0]: pkg.errs:Failure {EXCEPTION_MESSAGE}"])

    def test_exception_class_with_printed_text_listed_is_refused(self) -> None:
        sources = {
            "pkg/errs.py": (
                "class Failure(Exception):\n    pass\n\n\ndef report(err: Failure) -> str:\n"
                "    return type(err).__name__\n\n\nEXPECTED = 'Failure: boom'\n"
            )
        }
        literal = {"file": "pkg/errs.py", "line": 9, "from": "Failure: boom", "to": "Fault: boom"}
        got = self.refusals(sources, ("pkg.errs", "Failure", "Fault"), literals=(literal,))
        self.assertEqual(got, [f"py[0]: pkg.errs:Failure {EXCEPTION_MESSAGE}"])

    def test_exception_caught_by_name_before_printing_handler_is_refused(self) -> None:
        sources = {
            "pkg/errs.py": (
                "import traceback\n\n\nclass Failure(Exception):\n    pass\n\n\n"
                "def main() -> int:\n    try:\n        work()\n    except Failure:\n        return 1\n"
                "    except Exception:\n        traceback.print_exc()\n        return 2\n    return 0\n\n\n"
                "def work() -> None:\n    raise Failure('x')\n"
            )
        }
        got = self.refusals(sources, ("pkg.errs", "Failure", "Fault"))
        self.assertEqual(got, [f"py[0]: pkg.errs:Failure {EXCEPTION_MESSAGE}"])

    # Printed values (DQ-9).

    def test_annotated_instance_printed_refuses_class_rename(self) -> None:
        sources = {
            "pkg/model.py": "class Row:\n    pass\n",
            "pkg/show.py": 'from pkg.model import Row\n\n\ndef show(row: Row) -> None:\n    print(f"{row!r}")\n',
        }
        got = self.refusals(sources, ("pkg.model", "Row", "Record"))
        self.assertEqual(got, ["py[0]: pkg.model:Row: its name is printed at pkg/show.py:5"])

    def test_printed_class_with_listed_literal_is_still_refused(self) -> None:
        sources = {
            "pkg/model.py": "class Row:\n    pass\n",
            "pkg/show.py": (
                'from pkg.model import Row\n\n\ndef show(row: Row) -> None:\n    print(f"{row!r}")\n\n\n'
                "EXPECTED = '<Row>'\n"
            ),
        }
        literal = {"file": "pkg/show.py", "line": 8, "from": "<Row>", "to": "<Record>"}
        got = self.refusals(sources, ("pkg.model", "Row", "Record"), literals=(literal,))
        self.assertEqual(got, ["py[0]: pkg.model:Row: its name is printed at pkg/show.py:5"])

    def test_repr_of_a_string_does_not_refuse_class_rename(self) -> None:
        sources = {
            "pkg/model.py": "class Row:\n    pass\n",
            "pkg/show.py": (
                "from pkg.model import Row\n\n\ndef show(name: str) -> str:\n    made = Row()\n"
                "    return repr(name) + repr('Row') + str(len([made]))\n"
            ),
        }
        got = self.refusals(sources, ("pkg.model", "Row", "Record"))
        self.assertEqual(got, [])

    def test_class_printed_outside_except_binding_is_refused(self) -> None:
        sources = {
            "pkg/model.py": (
                "class Row:\n    pass\n\n\ndef describe() -> str:\n    try:\n        item = Row()\n"
                "    except ValueError as err:\n        return str(err)\n    return type(item).__name__\n"
            )
        }
        got = self.refusals(sources, ("pkg.model", "Row", "Record"))
        self.assertEqual(got, ["py[0]: pkg.model:Row: its name is printed at pkg/model.py:10"])

    # A class or function printed by its own name (break-it E7). One form per line 6 of label().

    PRINTED_FORMS = (
        "{name}.__name__",
        "{name}.__qualname__",
        "repr({name})",
        "str({name})",
        "format({name})",
        'f"{{{name}}}"',
        '"%s" % {name}',
        '"{{}}".format({name})',
        "print({name})",
    )

    def test_class_printed_by_its_own_name_is_refused(self) -> None:
        for form in self.PRINTED_FORMS:
            with self.subTest(form=form):
                printed = form.format(name="Widget")
                sources = {
                    "pkg/shape.py": f"class Widget:\n    pass\n\n\ndef label() -> object:\n    return {printed}\n"
                }
                got = self.refusals(sources, ("pkg.shape", "Widget", "Gadget"))
                self.assertEqual(got, ["py[0]: pkg.shape:Widget: its name is printed at pkg/shape.py:6"])

    def test_function_printed_by_its_own_name_is_refused(self) -> None:
        for form in self.PRINTED_FORMS:
            with self.subTest(form=form):
                printed = form.format(name="make")
                sources = {
                    "pkg/shape.py": f"def make() -> int:\n    return 1\n\n\ndef label():\n    return {printed}\n"
                }
                got = self.refusals(sources, ("pkg.shape", "make", "build"))
                self.assertEqual(got, ["py[0]: pkg.shape:make: its name is printed at pkg/shape.py:6"])

    def test_class_used_without_printing_its_name_is_equal(self) -> None:
        for used in ("Widget()", "isinstance(x, Widget)", "Widget.attr", "type(x).__name__"):
            with self.subTest(used=used):
                sources = {
                    "pkg/shape.py": (
                        f"class Widget:\n    attr = 1\n\n\ndef label(x: str) -> object:\n    return {used}\n"
                    )
                }
                self.assertEqual(self.refusals(sources, ("pkg.shape", "Widget", "Gadget")), [])

    def test_function_used_without_printing_its_name_is_equal(self) -> None:
        for used in ("make()", "str(make())", 'f"{make()}"', "make.__doc__", "callable(make)"):
            with self.subTest(used=used):
                sources = {
                    "pkg/shape.py": f"def make() -> int:\n    return 1\n\n\ndef label() -> object:\n    return {used}\n"
                }
                self.assertEqual(self.refusals(sources, ("pkg.shape", "make", "build")), [])

    # Names printed through a nested object (P-E7b).

    NESTED = (
        "class Widget:\n    limit = 3\n\n    class Part:\n        pass\n\n    def run(self):\n        return 1\n\n"
        "    @property\n    def size(self):\n        return 2\n\n    def label(self):\n        return {inside}\n\n\n"
        "def label(widget: Widget):\n    return {outside}\n"
    )

    def test_nested_object_printed_inside_its_renamed_class_is_refused(self) -> None:
        for printed in (
            "self.run.__qualname__",
            "repr(self.run)",
            'f"{self.run}"',
            "self.Part.__qualname__",
            "type(self.Part()).__qualname__",
        ):
            with self.subTest(printed=printed):
                sources = {"pkg/shape.py": self.NESTED.format(inside=printed, outside="0")}
                got = self.refusals(sources, ("pkg.shape", "Widget", "Gadget"))
                self.assertEqual(got, ["py[0]: pkg.shape:Widget: its name is printed at pkg/shape.py:15"])

    def test_nested_object_printed_outside_its_renamed_class_is_refused(self) -> None:
        for printed in (
            "Widget.run.__qualname__",
            "repr(Widget.run)",
            '"%s" % Widget.run',
            "widget.run.__qualname__",
            "repr(widget.run)",
            "Widget.Part.__qualname__",
            "repr(Widget.Part)",
            "repr(Widget.Part())",
        ):
            with self.subTest(printed=printed):
                sources = {"pkg/shape.py": self.NESTED.format(inside="0", outside=printed)}
                got = self.refusals(sources, ("pkg.shape", "Widget", "Gadget"))
                self.assertEqual(got, ["py[0]: pkg.shape:Widget: its name is printed at pkg/shape.py:19"])

    def test_nested_object_used_without_printing_its_renamed_class_is_equal(self) -> None:
        for inside, outside in (
            ("self.run()", "Widget.run.__name__"),
            ("repr(self.run())", "widget.run()"),
            ("self.run.__name__", "widget.run.__name__"),
            ('f"{self.size}"', 'f"{widget.size}"'),
            ('f"{self.limit}"', 'f"{Widget.limit}"'),
            ("self.Part.__name__", "type(Widget.Part()).__name__"),
        ):
            with self.subTest(inside=inside, outside=outside):
                sources = {"pkg/shape.py": self.NESTED.format(inside=inside, outside=outside)}
                self.assertEqual(self.refusals(sources, ("pkg.shape", "Widget", "Gadget")), [])

    def test_bound_method_inherited_from_a_base_printed_is_refused(self) -> None:
        base = (
            "class Base:\n    @classmethod\n    def make(cls):\n        return 1\n\n"
            "    def run(self):\n        return 1\n"
        )
        for printed in ("repr(widget.run)", "repr(Widget.make)", "repr(Widget().run)"):
            with self.subTest(printed=printed):
                sources = {
                    "pkg/shape.py": (
                        f"{base}\n\nclass Widget(Base):\n    pass\n\n\n"
                        f"def label(widget: Widget):\n    return {printed}\n"
                    )
                }
                got = self.refusals(sources, ("pkg.shape", "Widget", "Gadget"))
                self.assertEqual(got, ["py[0]: pkg.shape:Widget: its name is printed at pkg/shape.py:15"])

    def test_value_bound_by_another_module_printed_refuses_class_rename(self) -> None:
        sources = {
            "pkg/shape.py": "class Widget:\n    pass\n\n\ncurrent = None\n",
            "pkg/show.py": "from pkg import shape\n\nshape.current = shape.Widget()\nprint(shape.current)\n",
        }
        got = self.refusals(sources, ("pkg.shape", "Widget", "Gadget"))
        self.assertEqual(got, ["py[0]: pkg.shape:Widget: its name is printed at pkg/show.py:4"])

    OUTER = (
        "def outer():\n    def inner():\n        return 1\n\n    class Part:\n        pass\n\n    return {printed}\n"
    )

    def test_nested_object_printed_inside_its_renamed_function_is_refused(self) -> None:
        for printed in (
            "inner.__qualname__",
            "repr(inner)",
            "print(inner)",
            "Part.__qualname__",
            "repr(Part())",
        ):
            with self.subTest(printed=printed):
                sources = {"pkg/shape.py": self.OUTER.format(printed=printed)}
                got = self.refusals(sources, ("pkg.shape", "outer", "renamed"))
                self.assertEqual(got, ["py[0]: pkg.shape:outer: its name is printed at pkg/shape.py:8"])

    def test_nested_object_used_without_printing_its_renamed_function_is_equal(self) -> None:
        for used in ("inner.__name__", "inner()", "repr(inner())", "Part.__name__", "Part()"):
            with self.subTest(used=used):
                sources = {"pkg/shape.py": self.OUTER.format(printed=used)}
                self.assertEqual(self.refusals(sources, ("pkg.shape", "outer", "renamed")), [])

    def test_lambda_printed_names_the_function_or_class_around_it(self) -> None:
        for renamed, source in (
            ("outer", "def outer():\n    return 1 and repr(lambda: 0)\n"),
            ("outer", "def outer():\n    thunk = lambda: 0; return repr(thunk)\n"),
            ("outer", "def outer():\n    thunk = lambda: 0; return thunk.__qualname__\n"),
            ("Widget", "class Widget:\n    thunk = lambda self: 0; print(thunk)\n"),
        ):
            with self.subTest(source=source):
                got = self.refusals({"pkg/shape.py": source}, ("pkg.shape", renamed, "renamed"))
                self.assertEqual(got, [f"py[0]: pkg.shape:{renamed}: its name is printed at pkg/shape.py:2"])

    def test_lambda_used_without_printing_the_function_around_it_is_equal(self) -> None:
        for source in (
            "def outer():\n    thunk = lambda: 0\n    return thunk.__name__\n",
            "def outer():\n    thunk = lambda: 0\n    return repr(thunk())\n",
            "def outer():\n    return 0\n\n\nthunk = lambda: 0\nprint(thunk)\n",
        ):
            with self.subTest(source=source):
                self.assertEqual(self.refusals({"pkg/shape.py": source}, ("pkg.shape", "outer", "renamed")), [])

    def test_method_of_a_record_printed_by_its_own_name_is_refused(self) -> None:
        for printed in ("Row.run.__name__", "repr(Row.run)"):
            with self.subTest(printed=printed):
                sources = {
                    "pkg/model.py": (
                        "import dataclasses\n\n\n@dataclasses.dataclass\nclass Row:\n    count: int\n\n"
                        f"    def run(self):\n        return 1\n\n\nSHOWN = {printed}\n"
                    )
                }
                got = self.refusals(sources, ("pkg.model", "Row.run", "go"))
                self.assertEqual(got, ["py[0]: pkg.model:Row.run: its name is printed at pkg/model.py:12"])

    # Names printed through an alias (P-E7b).

    ALIAS_FORMS = ("print(alias)", "repr(alias)", "alias.__name__", "alias.__qualname__", 'f"{alias}"')

    def test_alias_printed_at_module_level_is_refused(self) -> None:
        for printed in self.ALIAS_FORMS:
            with self.subTest(printed=printed):
                sources = {"pkg/shape.py": f"def make():\n    return 1\n\n\nalias = make\n{printed}\n"}
                got = self.refusals(sources, ("pkg.shape", "make", "build"))
                self.assertEqual(got, ["py[0]: pkg.shape:make: its name is printed at pkg/shape.py:6"])

    def test_alias_printed_inside_a_function_is_refused(self) -> None:
        for printed in self.ALIAS_FORMS:
            with self.subTest(printed=printed):
                sources = {
                    "pkg/shape.py": (
                        f"def make():\n    return 1\n\n\ndef label():\n    alias = make\n    return {printed}\n"
                    )
                }
                got = self.refusals(sources, ("pkg.shape", "make", "build"))
                self.assertEqual(got, ["py[0]: pkg.shape:make: its name is printed at pkg/shape.py:7"])

    def test_every_way_an_alias_is_bound_is_refused(self) -> None:
        for bound in (
            "alias: object = make",
            "first = make; alias = first",
            "alias, other = make, len",
            "alias = make if FLAG else len",
            "(alias := make)",
            "for alias in (len, make): pass",
            "alias = make; alias = len",
        ):
            with self.subTest(bound=bound):
                sources = {"pkg/shape.py": f"def make():\n    return 1\n\n\nFLAG = 1\n{bound}\nprint(alias)\n"}
                got = self.refusals(sources, ("pkg.shape", "make", "build"))
                self.assertEqual(got, ["py[0]: pkg.shape:make: its name is printed at pkg/shape.py:7"])

    def test_class_or_nested_object_printed_through_an_alias_is_refused(self) -> None:
        for bound, printed in (
            ("Widget", "alias.__name__"),
            ("Widget", "repr(alias)"),
            ("Widget", "repr(alias())"),
            ("Widget.run", "alias.__qualname__"),
            ("Widget.run", "repr(alias)"),
        ):
            with self.subTest(bound=bound, printed=printed):
                sources = {
                    "pkg/shape.py": (
                        "class Widget:\n    def run(self):\n        return 1\n\n\n"
                        f"def label():\n    alias = {bound}\n    return {printed}\n"
                    )
                }
                got = self.refusals(sources, ("pkg.shape", "Widget", "Gadget"))
                self.assertEqual(got, ["py[0]: pkg.shape:Widget: its name is printed at pkg/shape.py:8"])

    def test_alias_of_another_module_printed_is_refused(self) -> None:
        sources = {
            "pkg/shape.py": "def make():\n    return 1\n\n\nalias = make\n",
            "pkg/show.py": "from pkg.shape import alias\n\nprint(alias)\n",
        }
        got = self.refusals(sources, ("pkg.shape", "make", "build"))
        self.assertEqual(got, ["py[0]: pkg.shape:make: its name is printed at pkg/show.py:3"])

    HUB = {
        "pkg/shape.py": "def make():\n    return 1\n\n\nclass Widget:\n    def run(self):\n        return 1\n",
        "pkg/hub.py": "from pkg.shape import Widget, make as build\n",
        "pkg/far.py": "try:\n    from pkg.hub import Widget, build\nexcept ImportError:\n    build = None\n",
    }

    def test_name_imported_again_by_another_module_printed_is_refused(self) -> None:
        for name, imported, printed in (
            ("make", "from pkg import hub", "print(hub.build)"),
            ("make", "from pkg.hub import build", "print(build)"),
            ("make", "from pkg import far", "far.build.__name__"),
            ("Widget", "from pkg import hub", "repr(hub.Widget)"),
            ("Widget", "from pkg import hub", "print(hub.Widget())"),
            ("Widget", "from pkg import far", "far.Widget.run.__qualname__"),
            ("Widget", "from pkg import hub", "def show(rows: list[hub.Widget]): print(rows)"),
        ):
            with self.subTest(imported=imported, printed=printed):
                sources = {**self.HUB, "pkg/show.py": f"{imported}\n\n{printed}\n"}
                got = self.refusals(sources, ("pkg.shape", name, "renamed"))
                self.assertEqual(got, [f"py[0]: pkg.shape:{name}: its name is printed at pkg/show.py:3"])

    def test_value_typed_through_an_annotation_alias_printed_is_refused(self) -> None:
        for alias in ("Rows = list[Widget]", "type Rows = list[Widget]", "Rows = 'a' and list[Widget]"):
            with self.subTest(alias=alias):
                source = f"class Widget:\n    pass\n\n\n{alias}\ndef show(rows: Rows): print(rows)\n"
                got = self.refusals({"pkg/shape.py": source}, ("pkg.shape", "Widget", "renamed"))
                self.assertEqual(got, ["py[0]: pkg.shape:Widget: its name is printed at pkg/shape.py:6"])

    def test_name_imported_again_used_without_printing_it_is_equal(self) -> None:
        for used in ("hub.build()", "print(hub.build())", "hub.Widget.run.__name__", "print(hub.other)"):
            with self.subTest(used=used):
                sources = {**self.HUB, "pkg/show.py": f"from pkg import hub\n\n{used}\n"}
                self.assertEqual(self.refusals(sources, ("pkg.shape", "make", "renamed")), [])
                self.assertEqual(self.refusals(sources, ("pkg.shape", "Widget", "renamed")), [])

    def test_alias_used_without_printing_its_name_is_equal(self) -> None:
        for bound, used in (
            ("make", "alias()"),
            ("make", "print(alias())"),
            ("make()", "print(alias)"),
            ("len", "print(alias)"),
            ("alias", "print(alias)"),
        ):
            with self.subTest(bound=bound, used=used):
                sources = {"pkg/shape.py": f"def make():\n    return 1\n\n\nalias = {bound}\n{used}\n"}
                self.assertEqual(self.refusals(sources, ("pkg.shape", "make", "build")), [])

    def test_nested_method_name_printed_through_an_alias_is_equal(self) -> None:
        sources = {
            "pkg/shape.py": (
                "class Widget:\n    def run(self):\n        return 1\n\n\n"
                "def label():\n    alias = Widget.run\n    return alias.__name__\n"
            )
        }
        self.assertEqual(self.refusals(sources, ("pkg.shape", "Widget", "Gadget")), [])

    # Printed through more run-time forms (P-PRINT3).

    LATE = (
        "import threading\n\n\nclass Widget(threading.Thread):\n    def walk(self):\n        yield 1\n\n\n"
        "def make():\n    yield 1\n\n\nasync def fetch():\n    return 1\n\n\n"
        "def plain():\n    return 1\n\n\ndef label(widget: Widget, text: str):\n    return {printed}\n"
    )

    def late(self, name: str, printed: str) -> list[str]:
        return self.refusals({"pkg/shape.py": self.LATE.format(printed=printed)}, ("pkg.shape", name, "renamed"))

    def assert_printed(self, name: str, *forms: str) -> None:
        for printed in forms:
            with self.subTest(name=name, printed=printed):
                self.assertEqual(
                    self.late(name, printed), [f"py[0]: pkg.shape:{name}: its name is printed at pkg/shape.py:22"]
                )

    def assert_not_printed(self, name: str, *forms: str) -> None:
        for printed in forms:
            with self.subTest(name=name, printed=printed):
                self.assertEqual(self.late(name, printed), [])

    def test_class_of_an_instance_printed_is_refused(self) -> None:
        self.assert_printed(
            "Widget",
            "print(type(widget))",
            "repr(widget.__class__)",
            'f"{type(widget)}"',
            '"%s" % type(Widget())',
            "print(kind := type(widget))",
            "getattr(type(widget), 'x') or (type(widget) if text else 1).__qualname__",
        )

    def test_class_of_another_value_printed_is_equal(self) -> None:
        self.assert_not_printed("Widget", "print(type(text))", "repr(text.__class__)", "type(widget) is int")
        self.assert_not_printed("plain", "print(type(plain))", "repr(plain.__class__)")

    def test_element_of_a_printed_display_is_refused(self) -> None:
        displays = (
            "print([{x}])",
            'f"{{({x},)}}"',
            "repr({{{x}}})",
            "str({{1: {x}}})",
            "str({{{x}: 1}})",
            "print([[1, ({x},)]])",
            "print(*[{x}])",
            "print([*({x}, 2)])",
            "repr({{**{{1: {x}}}}})",
            '"%s" % [{x}]',
            '"{{}}".format(*[{x}])',
            "print([each for each in ({x},)])",
            "print(row := [{x}])",
        )
        for name in ("Widget", "plain"):
            self.assert_printed(name, *(d.format(x=name) for d in displays))

    def test_element_of_a_display_bound_to_a_name_and_printed_is_refused(self) -> None:
        for printed in ("print(row)", 'f"{row}"', "print(*row)", "print([*row])"):
            with self.subTest(printed=printed):
                source = f"def make():\n    return 1\n\n\nrow = [make]\n{printed}\n"
                got = self.refusals({"pkg/shape.py": source}, ("pkg.shape", "make", "build"))
                self.assertEqual(got, ["py[0]: pkg.shape:make: its name is printed at pkg/shape.py:6"])

    def test_value_spread_and_printed_by_one_call_is_refused(self) -> None:
        source = "def make():\n    return 1\n\n\nrow = make\nprint([*row, row])\n"
        got = self.refusals({"pkg/shape.py": source}, ("pkg.shape", "make", "build"))
        self.assertEqual(got, ["py[0]: pkg.shape:make: its name is printed at pkg/shape.py:6"])

    def test_generator_defined_twice_printed_is_refused(self) -> None:
        for first, second in (("yield", "return"), ("return", "yield")):
            with self.subTest(first=first):
                source = (
                    f"def make():\n    {first} 1\n\n\ndef label(): return repr(make())\n\n\n"
                    f"def make():\n    {second} 1\n"
                )
                got = self.refusals({"pkg/shape.py": source}, ("pkg.shape", "make", "build"))
                self.assertEqual(got, ["py[0]: pkg.shape:make: its name is printed at pkg/shape.py:5"])

    def test_renamed_method_printed_through_a_typed_instance_is_refused(self) -> None:
        for printed in ("widget.run.__name__", "repr(widget.run)", "repr(Widget().run)", "print(widget.walk())"):
            with self.subTest(printed=printed):
                source = (
                    "class Widget:\n    def run(self):\n        return 1\n\n    def walk(self):\n        yield 1\n\n\n"
                    f"def label(widget: Widget):\n    return {printed}\n"
                )
                method = "walk" if "walk" in printed else "run"
                got = self.refusals({"pkg/shape.py": source}, ("pkg.shape", f"Widget.{method}", "go"))
                self.assertEqual(got, [f"py[0]: pkg.shape:Widget.{method}: its name is printed at pkg/shape.py:10"])

    def test_renamed_method_used_through_a_typed_instance_is_equal(self) -> None:
        for used in (
            "widget.run()",
            "repr(widget.run())",
            "repr(widget.walk)",
            "list(widget.walk())",
            "repr(text.run)",
        ):
            with self.subTest(used=used):
                source = (
                    "class Widget:\n    def run(self):\n        return 1\n\n    def walk(self):\n        yield 1\n\n\n"
                    f"def label(widget: Widget, text: str):\n    return {used}\n"
                )
                self.assertEqual(self.refusals({"pkg/shape.py": source}, ("pkg.shape", "Widget.run", "go")), [])

    def test_display_without_the_renamed_object_printed_is_equal(self) -> None:
        self.assert_not_printed(
            "plain", "print([plain()])", "str({1: plain()})", "[plain]", "print([text])", "print(*[plain()])"
        )

    def test_class_body_read_of_qualname_is_refused(self) -> None:
        for renamed, source in (
            ("Widget", "class Widget:\n    tag = __qualname__\n"),
            ("Widget", "class Widget:\n    class Part: tag = __qualname__\n"),
            ("outer", "def outer():\n    class Part: tag = __qualname__\n"),
        ):
            with self.subTest(source=source):
                got = self.refusals({"pkg/shape.py": source}, ("pkg.shape", renamed, "renamed"))
                self.assertEqual(got, [f"py[0]: pkg.shape:{renamed}: its name is printed at pkg/shape.py:2"])

    def test_qualname_not_of_the_renamed_class_is_equal(self) -> None:
        for source in (
            "class Widget:\n    tag = __module__\n",
            "class Other:\n    tag = __qualname__\n\n\nclass Widget:\n    pass\n",
        ):
            with self.subTest(source=source):
                self.assertEqual(self.refusals({"pkg/shape.py": source}, ("pkg.shape", "Widget", "renamed")), [])

    def test_name_read_by_getattr_is_refused(self) -> None:
        self.assert_printed(
            "Widget",
            'getattr(Widget, "__name__")',
            'getattr(Widget, "__qualname__", "")',
            'getattr(Widget.walk, "__qualname__")',
            'getattr(type(widget), "__name__")',
            'getattr(widget.__class__, "__name__")',
        )
        self.assert_printed("plain", 'getattr(plain, "__name__")', 'getattr(plain, "__qualname__", None)')

    def test_other_read_by_getattr_is_equal(self) -> None:
        self.assert_not_printed("plain", 'getattr(plain, "__doc__")', 'getattr(text, "__name__", "")')
        self.assert_not_printed("Widget", 'getattr(Widget.walk, "__name__")')

    def test_generator_or_coroutine_printed_is_refused(self) -> None:
        self.assert_printed("make", "print(make())", 'f"{make()}"', "make().__name__", "repr([make()])")
        self.assert_printed("fetch", "print(fetch())", "fetch().__qualname__")
        self.assert_printed("Widget", "print(widget.walk())", "repr(Widget().walk())", "widget.walk().__qualname__")

    def test_generator_expression_or_generator_property_printed_is_refused(self) -> None:
        for renamed, source in (
            ("outer", "def outer(rows):\n    return repr(r for r in rows)\n"),
            ("outer", "def outer(rows):\n    each = (r for r in rows); return each.__qualname__\n"),
            (
                "Widget",
                "class Widget:\n    def label(self): return repr(self.rows)\n\n"
                "    @property\n    def rows(self):\n        yield 1\n",
            ),
        ):
            with self.subTest(source=source):
                got = self.refusals({"pkg/shape.py": source}, ("pkg.shape", renamed, "renamed"))
                self.assertEqual(got, [f"py[0]: pkg.shape:{renamed}: its name is printed at pkg/shape.py:2"])

    def test_generator_used_without_printing_it_is_equal(self) -> None:
        self.assert_not_printed("make", "list(make())", "print(list(make()))", "print(*make())", "print(next(make()))")
        self.assert_not_printed("fetch", "fetch().close()")
        self.assert_not_printed("plain", "print(plain())")
        self.assert_not_printed("Widget", "widget.walk().__name__", "print(list(widget.walk()))")
        source = "def outer(rows):\n    def inner():\n        yield 1\n\n    return 1\n\n\nprint(outer([]))\n"
        self.assertEqual(self.refusals({"pkg/shape.py": source}, ("pkg.shape", "outer", "renamed")), [])

    def test_bound_method_of_a_standard_library_base_printed_is_refused(self) -> None:
        self.assert_printed(
            "Widget",
            "print(widget.start)",
            "repr(Widget().join)",
            'f"{widget.__init__}"',
            "print(bound := widget.start)",
            "print([widget.start])",
        )
        source = (
            "import typing\n\n\nclass Row(typing.NamedTuple):\n    size: int\n\n\n"
            "def label(row: Row):\n    return repr(row._asdict)\n"
        )
        got = self.refusals({"pkg/shape.py": source}, ("pkg.shape", "Row", "renamed"))
        self.assertEqual(got, ["py[0]: pkg.shape:Row: its name is printed at pkg/shape.py:9"])

    def test_data_of_a_standard_library_base_printed_is_equal(self) -> None:
        self.assert_not_printed(
            "Widget", "print(widget.name)", "print(widget.is_alive())", "widget.start()", "widget.start.__name__"
        )
        source = (
            "import typing\n\n\nclass Row(typing.NamedTuple):\n    count: int\n\n\n"
            "def label(row: Row):\n    return repr(row.count)\n"
        )
        self.assertEqual(self.refusals({"pkg/shape.py": source}, ("pkg.shape", "Row", "renamed")), [])

    def test_plain_dataclass_in_printing_module_is_equal(self) -> None:
        sources = {
            "pkg/model.py": (
                "import dataclasses\n\n\n@dataclasses.dataclass\nclass Row:\n    count: int\n\n\n"
                "def show(total: int) -> None:\n    row = Row(count=total)\n"
                '    print(row.count, f"{total} rows")\n'
            )
        }
        got = self.refusals(sources, ("pkg.model", "Row", "Record"), ("pkg.model", "Row.count", "tally"))
        self.assertEqual(got, [])

    # Computed attribute names (NR-5).

    STEPS = (
        "class Steps:\n    def run_all(self, names: list[str]) -> None:\n        for name in names:\n"
        '            getattr(self, "step_" + name)()\n\n    def prepare(self) -> None:\n        pass\n\n'
        "    def step_load(self) -> None:\n        pass\n"
    )

    def test_rename_onto_getattr_pattern_is_refused(self) -> None:
        got = self.refusals({"pkg/tool.py": self.STEPS}, ("pkg.tool", "Steps.prepare", "step_prepare"))
        self.assertEqual(
            got,
            [
                "py[0]: pkg.tool:Steps.prepare (prepare or step_prepare) may be reached by a non-literal lookup at "
                "pkg/tool.py:4"
            ],
        )

    def test_rename_off_getattr_pattern_is_refused(self) -> None:
        got = self.refusals({"pkg/tool.py": self.STEPS}, ("pkg.tool", "Steps.step_load", "load"))
        self.assertEqual(
            got,
            [
                "py[0]: pkg.tool:Steps.step_load (step_load or load) may be reached by a non-literal lookup at "
                "pkg/tool.py:4"
            ],
        )

    def test_rename_outside_both_patterns_is_equal(self) -> None:
        got = self.refusals({"pkg/tool.py": self.STEPS}, ("pkg.tool", "Steps.prepare", "setup_all"))
        self.assertEqual(got, [])

    ROW = "class Row:\n    def total(self) -> int:\n        return 1\n"

    def test_attrgetter_non_literal_refuses_member_rename(self) -> None:
        sources = {
            "pkg/model.py": self.ROW,
            "pkg/use.py": (
                "import operator\n\nfrom pkg.model import Row\n\n\ndef pick(field: str, row: Row) -> object:\n"
                "    return operator.attrgetter(field)(row)\n"
            ),
        }
        got = self.refusals(sources, ("pkg.model", "Row.total", "sum_all"))
        self.assertEqual(
            got,
            ["py[0]: pkg.model:Row.total (total or sum_all) may be reached by a non-literal lookup at pkg/use.py:7"],
        )

    def test_methodcaller_non_literal_refuses_member_rename(self) -> None:
        sources = {
            "pkg/model.py": self.ROW,
            "pkg/use.py": (
                "from operator import methodcaller\n\nfrom pkg.model import Row\n\n\n"
                "def call(field: str, row: Row) -> object:\n    return methodcaller(field)(row)\n"
            ),
        }
        got = self.refusals(sources, ("pkg.model", "Row.total", "sum_all"))
        self.assertEqual(
            got,
            ["py[0]: pkg.model:Row.total (total or sum_all) may be reached by a non-literal lookup at pkg/use.py:7"],
        )

    def test_setattr_non_literal_refuses_member_rename(self) -> None:
        sources = {
            "pkg/model.py": (
                "class Row:\n    def __init__(self) -> None:\n        self.total = 0\n\n"
                "    def assign(self, field: str) -> None:\n        setattr(self, field, 1)\n"
            )
        }
        got = self.refusals(sources, ("pkg.model", "Row.total", "tally"))
        self.assertEqual(
            got,
            ["py[0]: pkg.model:Row.total (total or tally) may be reached by a non-literal lookup at pkg/model.py:6"],
        )

    def test_delattr_non_literal_refuses_member_rename(self) -> None:
        sources = {
            "pkg/model.py": (
                "class Row:\n    def __init__(self) -> None:\n        self.total = 0\n\n"
                "    def drop(self, field: str) -> None:\n        delattr(self, field)\n"
            )
        }
        got = self.refusals(sources, ("pkg.model", "Row.total", "tally"))
        self.assertEqual(
            got,
            ["py[0]: pkg.model:Row.total (total or tally) may be reached by a non-literal lookup at pkg/model.py:6"],
        )

    def test_patch_multiple_double_star_refuses_member_rename(self) -> None:
        sources = {
            "pkg/model.py": self.ROW,
            "pkg/test_model.py": (
                "from unittest import mock\n\nfrom pkg.model import Row\n\n\n"
                "def patched(values: dict[str, object]) -> object:\n    return mock.patch.multiple(Row, **values)\n"
            ),
        }
        got = self.refusals(sources, ("pkg.model", "Row.total", "sum_all"))
        self.assertEqual(
            got,
            [
                "py[0]: pkg.model:Row.total (total or sum_all) may be reached by a non-literal lookup at "
                "pkg/test_model.py:7"
            ],
        )

    RUNNER = {
        "pkg/base.py": (
            'class Runner:\n    def dispatch(self, name: str) -> None:\n        getattr(self, "do_" + name)()\n'
        ),
        "pkg/child.py": (
            "from pkg.base import Runner\n\n\nclass Child(Runner):\n    def do_build(self) -> None:\n        pass\n\n"
            "    def helper(self) -> None:\n        pass\n"
        ),
    }

    def test_subclass_method_reached_by_base_getattr_is_refused(self) -> None:
        got = self.refusals(self.RUNNER, ("pkg.child", "Child.do_build", "do_compile"))
        self.assertEqual(
            got,
            [
                "py[0]: pkg.child:Child.do_build (do_build or do_compile) may be reached by a non-literal lookup at "
                "pkg/base.py:3"
            ],
        )

    def test_subclass_method_outside_getattr_pattern_is_equal(self) -> None:
        got = self.refusals(self.RUNNER, ("pkg.child", "Child.helper", "assist"))
        self.assertEqual(got, [])

    def test_member_of_class_reached_by_computed_name_is_refused(self) -> None:
        sources = {
            "pkg/model.py": self.ROW + "\n\ndef read(target: object, name: str) -> object:\n"
            "    return getattr(target, name)\n"
        }
        got = self.refusals(sources, ("pkg.model", "Row.total", "tally"))
        self.assertEqual(
            got,
            ["py[0]: pkg.model:Row.total (total or tally) may be reached by a non-literal lookup at pkg/model.py:7"],
        )

    def test_module_function_beside_computed_args_attribute_is_equal(self) -> None:
        sources = {
            "pkg/cli.py": (
                "import argparse\n\n\ndef build() -> None:\n    pass\n\n\nclass Job:\n    def start(self) -> None:\n"
                "        pass\n\n\ndef main() -> int:\n    parser = argparse.ArgumentParser()\n"
                '    parser.add_argument("--mode")\n    args = parser.parse_args()\n    for name in ("mode",):\n'
                "        print(getattr(args, name))\n    return 0\n"
            )
        }
        got = self.refusals(sources, ("pkg.cli", "build", "assemble"), ("pkg.cli", "Job.start", "begin"))
        self.assertEqual(got, [])

    # A top-level name looked up on its module.

    def test_module_name_with_non_literal_patch_object_is_refused(self) -> None:
        sources = {
            "pkg/work.py": WORK,
            "pkg/test_work.py": (
                "from unittest import mock\n\nfrom pkg import work\n\n\ndef patched(name: str) -> object:\n"
                "    return mock.patch.object(work, name)\n"
            ),
        }
        got = self.refusals(sources, ("pkg.work", "run_row", "run_entry"))
        self.assertEqual(got, ["py[0]: pkg.work:run_row may be looked up on its module at pkg/test_work.py:7"])

    def test_module_name_with_non_literal_getattr_on_module_is_refused(self) -> None:
        sources = {
            "pkg/work.py": WORK,
            "pkg/test_work.py": (
                'import pkg.work as work\n\n\ndef has(name: str) -> bool:\n    return hasattr(work, "run_" + name)\n'
            ),
        }
        got = self.refusals(sources, ("pkg.work", "run_row", "run_entry"))
        self.assertEqual(got, ["py[0]: pkg.work:run_row may be looked up on its module at pkg/test_work.py:5"])

    def test_module_name_whose_new_spelling_alone_matches_getattr_pattern_is_refused(self) -> None:
        sources = {
            "pkg/work.py": WORK,
            "pkg/test_work.py": (
                'import pkg.work as work\n\n\ndef has(name: str) -> bool:\n    return hasattr(work, f"step_{name}")\n'
            ),
        }
        got = self.refusals(sources, ("pkg.work", "check_row", "step_check"))
        self.assertEqual(got, ["py[0]: pkg.work:check_row may be looked up on its module at pkg/test_work.py:5"])

    def test_module_name_with_literal_patch_object_listed_is_equal(self) -> None:
        sources = {
            "pkg/work.py": WORK,
            "pkg/test_work.py": (
                "from unittest import mock\n\nfrom pkg import work\n\n\ndef patched() -> object:\n"
                '    return mock.patch.object(work, "run_row")\n'
            ),
        }
        literal = {"file": "pkg/test_work.py", "line": 7, "from": "run_row", "to": "run_entry"}
        got = self.refusals(sources, ("pkg.work", "run_row", "run_entry"), literals=(literal,))
        self.assertEqual(got, [])

    def test_module_name_outside_getattr_pattern_is_equal(self) -> None:
        sources = {
            "pkg/work.py": WORK,
            "pkg/test_work.py": (
                'import pkg.work as work\n\n\ndef has(name: str) -> bool:\n    return hasattr(work, "run_" + name)\n'
            ),
        }
        got = self.refusals(sources, ("pkg.work", "check_row", "verify_row"))
        self.assertEqual(got, [])

    # Hooks and dunders.

    def test_renamed_hook_is_refused(self) -> None:
        sources = {
            "pkg/test_tool.py": (
                "import unittest\n\n\nclass ToolTest(unittest.TestCase):\n    def setUp(self) -> None:\n"
                "        self.ready = True\n\n    def test_ready(self) -> None:\n"
                "        self.assertTrue(self.ready)\n\n\n"
                "class Row:\n    def __repr__(self) -> str:\n        return 'Row'\n\n    def show(self) -> str:\n"
                "        return 'row'\n"
            )
        }
        got = self.refusals(
            sources,
            ("pkg.test_tool", "ToolTest.setUp", "prepare"),
            ("pkg.test_tool", "Row.__repr__", "describe"),
            ("pkg.test_tool", "Row.show", "__str__"),
            ("pkg.test_tool", "ToolTest.test_ready", "test_is_ready"),
        )
        self.assertEqual(
            got,
            [
                "py[0]: pkg.test_tool:ToolTest.setUp overrides unittest.case.TestCase.setUp",
                "py[1]: pkg.test_tool:Row.__repr__ overrides object.__repr__",
                "py[2]: pkg.test_tool:Row.show overrides object.__str__",
            ],
        )

    # argparse.

    def test_argparse_dest_rename_is_refused(self) -> None:
        sources = {
            "pkg/cli.py": (
                "import argparse\n\n\nclass Options:\n    def __init__(self) -> None:\n        self.dry_run = False\n"
                "        self.label = ''\n\n\ndef main() -> Options:\n    parser = argparse.ArgumentParser()\n"
                '    parser.add_argument("--dry-run", action="store_true")\n'
                '    parser.add_argument("--out", dest="target")\n    options = Options()\n'
                "    options.dry_run = parser.parse_args().dry_run\n    return options\n"
            )
        }
        got = self.refusals(
            sources,
            ("pkg.cli", "Options.dry_run", "rehearse"),
            ("pkg.cli", "Options.label", "target"),
            ("pkg.cli", "main", "entry"),
        )
        self.assertEqual(
            got,
            [
                'py[0]: pkg.cli:Options.dry_run: "dry_run" is an argparse dest; a CLI change is not a rename',
                'py[1]: pkg.cli:Options.label: "target" is an argparse dest; a CLI change is not a rename',
            ],
        )

    # Refused outright.

    def test_star_import_is_refused(self) -> None:
        sources = {
            "pkg/work.py": WORK,
            "pkg/use.py": "from pkg.work import *\n\n\ndef go() -> int:\n    return run_row()\n",
        }
        got = self.refusals(sources, ("pkg.work", "run_row", "run_entry"))
        self.assertEqual(got, ["py[0]: pkg.work:run_row: pkg.use has a star import at pkg/use.py:1"])

    def test_relative_import_is_refused(self) -> None:
        sources = {
            "pkg/__init__.py": "",
            "pkg/work.py": WORK,
            "pkg/use.py": "from .work import run_row\n\n\ndef go() -> int:\n    return run_row()\n",
        }
        got = self.refusals(sources, ("pkg.work", "run_row", "run_entry"))
        self.assertEqual(got, ["py[0]: pkg.work:run_row: pkg.use has a relative import at pkg/use.py:1"])

    def test_module_getattr_is_refused(self) -> None:
        sources = {"pkg/work.py": WORK + "\n\ndef __getattr__(name: str) -> object:\n    raise AttributeError(name)\n"}
        got = self.refusals(sources, ("pkg.work", "run_row", "run_entry"))
        self.assertEqual(got, ["py[0]: pkg.work:run_row: pkg.work has a module __getattr__ at pkg/work.py:9"])


if __name__ == "__main__":
    unittest.main()
