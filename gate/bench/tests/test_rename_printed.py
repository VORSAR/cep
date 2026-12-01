"""Tests for gate/bench/rename_printed.py: the Python proof's refusals of a class or function used as a value and of a
printed name. Every expected message is written by hand."""

import unittest

from gate.bench.tests import test_rename_lookups


class PrintedRefusalsTest(unittest.TestCase):
    """Each refusal with its green twin."""

    def refusals(
        self,
        sources: dict[str, str],
        *entries: tuple[str, str, str],
        literals: tuple[dict[str, object], ...] = (),
    ) -> list[str]:
        return test_rename_lookups.lookup_refusals_of(self, sources, entries, literals)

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
        for used in ("make()", "str(make())", 'f"{make()}"', "make.__doc__"):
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
        self.assert_not_printed("plain", "repr(plain.__class__)")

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
        self.assert_not_printed("plain", "print([plain()])", "str({1: plain()})", "print([text])", "print(*[plain()])")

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
        self.assert_not_printed("plain", 'getattr(text, "__name__", "")')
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

    # Printed from inside the class, through a dunder call or through its dictionary (D-VALUE).

    INNER = (
        "import operator\n\n\nclass Base:\n    def run(self):\n        return 1\n\n\n"
        "class Widget(Base):\n    def show(self):\n        return {inside}\n\n"
        "    def walk(self):\n        yield 1\n\n\n"
        "def label(widget: Widget, text: str, unknown):\n    return {outside}\n"
    )

    def assert_inner(self, renamed: str, line: int, inside: str = "1", outside: str = "1") -> None:
        with self.subTest(inside=inside, outside=outside):
            source = self.INNER.format(inside=inside, outside=outside)
            got = self.refusals({"pkg/shape.py": source}, ("pkg.shape", renamed, "renamed"))
            expected = f"py[0]: pkg.shape:{renamed}: its name is printed at pkg/shape.py:{line}"
            self.assertEqual(got, [expected] if line else [])

    def test_class_cell_printed_in_a_method_is_refused(self) -> None:
        for inside in (
            "__class__.__name__",
            "print(__class__)",
            "repr(__class__())",
            "[lambda: __class__.__qualname__]",
            "__class__.walk.__qualname__",
        ):
            self.assert_inner("Widget", 11, inside=inside)
        self.assert_inner("Widget", 0, inside="__class__()")
        self.assert_inner("Widget", 0, inside="__class__.walk(self)")

    def test_class_cell_used_as_a_value_is_refused(self) -> None:
        source = self.INNER.format(inside="[__class__]", outside="1")
        got = self.refusals({"pkg/shape.py": source}, ("pkg.shape", "Widget", "renamed"))
        self.assertEqual(got, ["py[0]: pkg.shape:Widget: used as a value at pkg/shape.py:11; its name may be printed"])

    def test_super_printed_is_refused(self) -> None:
        for inside in ("print(super())", "print(super().run)", "repr(super().run)"):
            self.assert_inner("Widget", 11, inside=inside)
            self.assert_inner("Base", 11, inside=inside)
        self.assert_inner("Widget", 0, inside="super().run()")
        self.assert_inner("Widget", 0, inside="print(super().run())")

    def test_method_read_through_super_is_refused(self) -> None:
        source = self.INNER.format(inside="super().run", outside="1")
        got = self.refusals({"pkg/shape.py": source}, ("pkg.shape", "Base.run", "renamed"))
        self.assertEqual(
            got, ["py[0]: pkg.shape:Base.run: used as a value at pkg/shape.py:11; its name may be printed"]
        )

    def test_dunder_call_of_an_instance_is_refused(self) -> None:
        for outside in (
            "widget.__repr__()",
            "widget.__str__()",
            "widget.__format__('')",
            "Widget().__repr__()",
            "object.__repr__(widget)",
        ):
            self.assert_inner("Widget", 18, outside=outside)
        self.assert_inner("Widget", 0, outside="text.__repr__()")
        self.assert_inner("Widget", 0, outside="object.__repr__(text)")
        self.assert_inner("Widget.show", 0, outside="widget.__repr__()")

    def test_dictionary_of_a_class_printed_is_refused(self) -> None:
        for outside in ("print(vars(type(widget)))", "print(Widget.__dict__)", "repr(type(widget).__dict__)"):
            self.assert_inner("Widget", 18, outside=outside)
        self.assert_inner("Widget", 0, outside="print(vars(text))")
        self.assert_inner("Widget", 0, outside="vars(widget)")

    def test_name_read_by_attrgetter_is_refused(self) -> None:
        for outside in (
            "operator.attrgetter('__class__.__name__')(widget)",
            "operator.attrgetter('__name__')(type(widget))",
            "operator.attrgetter('walk', '__class__')(widget)",
        ):
            self.assert_inner("Widget", 18, outside=outside)
        self.assert_inner("Widget", 0, outside="operator.attrgetter('__class__.__name__')(text)")
        self.assert_inner("Widget", 0, outside="operator.attrgetter('__doc__')(widget)")

    def test_method_of_an_untyped_receiver_printed_is_refused(self) -> None:
        self.assert_inner("Widget.walk", 18, outside="unknown.walk.__name__")
        self.assert_inner("Widget.walk", 18, outside="print(unknown.walk())")
        self.assert_inner("Widget.walk", 0, outside="unknown.walk()")
        self.assert_inner("Widget.walk", 0, outside="print(text.walk())")

    def test_field_of_a_record_typed_through_a_type_alias_printed_is_refused(self) -> None:
        source = (
            "import typing\n\n\nclass Row(typing.NamedTuple):\n    count: int\n\n\ntype Rows = list[Row]\n\n\n"
            "def show(rows: Rows):\n    print(rows)\n"
        )
        got = self.refusals({"pkg/shape.py": source}, ("pkg.shape", "Row.count", "tally"))
        self.assertEqual(got, ["py[0]: pkg.shape:Row.count: its name is printed at pkg/shape.py:12"])

    # A class or function used as a value (D-VALUE): line 2 of pkg/use.py uses it.

    VALUE_SHAPE = (
        "class Widget:\n    size = 1\n\n    class Part:\n        pass\n\n    def run(self):\n        return 1\n\n"
        "    @property\n    def wide(self):\n        return 1\n\n\ndef make(widget=None):\n    return widget\n"
    )

    def used_on_line_two(self, renamed: str, line: str, imported: str = "Widget, make") -> list[str]:
        sources = {"pkg/shape.py": self.VALUE_SHAPE, "pkg/use.py": f"from pkg.shape import {imported}\n{line}\n"}
        return self.refusals(sources, ("pkg.shape", renamed, "renamed"))

    def test_class_or_function_used_as_a_value_is_refused(self) -> None:
        for form in (
            "kept = {}",
            "len({})",
            "kept = [{}]",
            "kept = dict(a={})",
            "kept = {{1: {}}}",
            "def give(): return {}",
            "def take(kind={}): pass",
            "kept = list is {}",
            "def flow(): yield {}",
            "kept = lambda: {}",
            "kept = 1 if len([]) else {}",
            "type Kind = {}",
            "isinstance(1, (kept := {}))",
            "try: pass\nexcept (kept := {}): pass",
        ):
            for renamed in ("Widget", "make", "Widget.Part", "Widget.run"):
                with self.subTest(form=form, renamed=renamed):
                    line = form.format(renamed)
                    got = self.used_on_line_two(renamed, line)
                    at = 3 if "except" in form else 2
                    expected = (
                        f"py[0]: pkg.shape:{renamed}: used as a value at pkg/use.py:{at}; its name may be printed"
                    )
                    self.assertEqual(got, [expected])

    def test_value_use_that_prints_nothing_is_refused(self) -> None:
        for line in (
            "kept = make",
            "callable(make)",
            "print(type(make))",
            "kept = [make]; kept[0]()",
            "kept = getattr(make, '__doc__')",
            "kept = make; print(kept())",
        ):
            with self.subTest(line=line):
                self.assertEqual(
                    self.used_on_line_two("make", line),
                    ["py[0]: pkg.shape:make: used as a value at pkg/use.py:2; its name may be printed"],
                )

    def test_method_read_and_not_called_is_refused(self) -> None:
        for line in (
            "def keep(widget: Widget): return widget.run",
            "def keep(widget: Widget): return [widget.run]",
            "kept = Widget().run",
            "kept = Widget.run",
            "def keep(unknown): return unknown.run",
            "class Child(Widget):\n    def walk(self): return self.run",
        ):
            with self.subTest(line=line):
                got = self.used_on_line_two("Widget.run", line)
                at = 3 if line.startswith("class") else 2
                expected = f"py[0]: pkg.shape:Widget.run: used as a value at pkg/use.py:{at}; its name may be printed"
                self.assertEqual(got, [expected])

    def test_name_imported_again_used_as_a_value_is_refused(self) -> None:
        sources = {
            "pkg/shape.py": self.VALUE_SHAPE,
            "pkg/hub.py": "from pkg.shape import make as build\n",
            "pkg/use.py": "from pkg import hub\nkept = [hub.build]\n",
        }
        got = self.refusals(sources, ("pkg.shape", "make", "renamed"))
        self.assertEqual(got, ["py[0]: pkg.shape:make: used as a value at pkg/use.py:2; its name may be printed"])

    def test_class_or_function_used_but_not_as_a_value_is_equal(self) -> None:
        for line in (
            "Widget()",
            "kept = [make()]",
            "class Child(Widget): pass",
            "class Child(Widget[int]): pass",
            "@make\ndef other(): pass",
            "@Widget\ndef other(): pass",
            "kept: Widget = make()",
            "def keep(widget: list[Widget]) -> Widget | None: pass",
            "def keep(widget: 'Widget') -> 'list[Widget]': pass",
            "kept = isinstance(1, (Widget, int))",
            "kept = issubclass(int, Widget)",
            "try: pass\nexcept Widget: pass",
            "match 1:\n    case Widget(): pass",
            "from pkg.shape import Widget as Shape",
            "kept = Widget.size",
            "def keep(widget: Widget): return widget.wide",
        ):
            for renamed in ("Widget", "make", "Widget.wide"):
                with self.subTest(line=line, renamed=renamed):
                    self.assertEqual(self.used_on_line_two(renamed, line), [])

    def test_method_called_or_read_from_another_type_is_equal(self) -> None:
        for line in (
            "def keep(widget: Widget): return widget.run()",
            "def keep(text: str): return text.run",
            "import os\nkept = os.run",
        ):
            with self.subTest(line=line):
                self.assertEqual(self.used_on_line_two("Widget.run", line), [])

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
