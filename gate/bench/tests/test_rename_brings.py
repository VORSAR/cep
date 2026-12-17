"""gate/bench/rename_brings.py: whether a name imported from a support module may bring a test, over the forms the
module may bind it in. The proof's own cases (an import added, dropped, or moved with a test) are in
test_rename_pymoves.py and test_rename_pybodies.py."""

import unittest

from gate.bench import rename_brings, rename_scopes

S = "gate/zz/tests/support_a.py"
MS = "gate.zz.tests.support_a"
MO = "gate.zz.tests.support_b"
HEAD = (
    "import dataclasses\nimport datetime\nimport enum\nimport unittest\nfrom os import path\n"
    f"from {MO} import Other, OtherTest, alive\n\n\n"
    "class Base(unittest.TestCase):\n    def check(self):\n        self.assertTrue(True)\n\n\n"
    "class Plain:\n    pass\n\n\n"
)
OTHER = (
    "import unittest\n\n\ndef alive():\n    return 1\n\n\nclass Other(unittest.TestCase):\n    pass\n\n\n"
    "class OtherTest(unittest.TestCase):\n    def test_other(self):\n        pass\n"
)


class NamesTest(unittest.TestCase):
    def free(self, text: str, name: str = "X") -> bool:
        index = rename_scopes.index_modules({S: HEAD + text, "gate/zz/tests/support_b.py": OTHER})
        return rename_brings.Brings(index).name_brings_no_test(MS, name)

    def test_what_holds_no_test_is_free(self) -> None:
        for text in (
            "class X(Base):\n    LIMIT = 1\n",
            "class X(Base, Other):\n    def helper(self):\n        pass\n",
            "class X(Exception):\n    pass\n",
            "class X(enum.Enum):\n    A = 1\n",
            "class X:\n    tests = ()\n    test = 'text'\n    test_id: str\n",
            "@dataclasses.dataclass(frozen=True)\nclass X:\n    test: str\n",
            "X = Plain()\n",
            "X = datetime.datetime(2026, 1, 1)\n",
            "X = datetime.datetime(2026, 1, 1) + datetime.timedelta(days=1)\n",
            "X = path.join('a', 'b')\n",
            "import pathlib\n\nX = pathlib.Path('x')\n",
            "def made(x):\n    y = f'{x}'\n    return f'{y}!'\n\n\nX = made(1)\n",
            "import io\n\n\ndef made():\n    b = io.BytesIO()\n    return b.getvalue()\n\n\nX = made()\n",
            "def made(x):\n    if x:\n        return None\n    return Plain()\n\n\nX = made(1)\n",
            "def made():\n    yield OtherTest\n\n\nX = made()\n",
            "def made():\n    print(1)\n\n\nX = made()\n",
            "import contextlib\n\n\n@contextlib.contextmanager\ndef X():\n    yield OtherTest\n",
            "X = alive()\n",
            "X = f'{alive()}'.replace('a', 'b')\n",
            f"from {MO} import alive as X\n",
            f"from {MO} import Other as X\n",
            "from os.path import join as X\n",
            "import os.path as X\n",
        ):
            with self.subTest(text):
                self.assertTrue(self.free(text))

    def test_what_may_hold_a_test_is_not(self) -> None:
        for text in (
            "class X(Base):\n    def test_x(self):\n        pass\n",
            "class X(Base):\n    async def test_x(self):\n        pass\n",
            "class X(Base):\n    def runTest(self):\n        pass\n",
            "class X(unittest.FunctionTestCase):\n    pass\n",
            "class X(OtherTest):\n    pass\n",
            "class X(Base):\n    test_x = alive\n",
            "class X(Base):\n    class test_x:\n        pass\n",
            "class X(Base):\n    from os import getcwd as test_x\n",
            "class X(Base, metaclass=type):\n    pass\n",
            "class X(Base):\n    def __init_subclass__(cls):\n        pass\n",
            "@alive\nclass X(Base):\n    pass\n",
            "@alive\ndef X():\n    pass\n",
            "class X(gone):\n    pass\n",
            "class X(alive()):\n    pass\n",
            "class X(Base):\n    pass\n\n\nX = OtherTest\n",
            "X = OtherTest\n",
            "X = Base\n",
            "def made():\n    return OtherTest\n\n\nX = made()\n",
            "def made(x):\n    return x\n\n\nX = made(OtherTest)\n",
            "def made(x):\n    if x:\n        return OtherTest\n    return 1\n\n\nX = made(1)\n",
            "LIMIT = 1\n\n\ndef made(LIMIT):\n    return LIMIT + 1\n\n\nX = made(OtherTest)\n",
            "def made():\n    y = 1\n    y = OtherTest\n    return y\n\n\nX = made()\n",
            "def made():\n    return {'a': OtherTest}.pop('a')\n\n\nX = made()\n",
            "@alive\ndef made():\n    return 1\n\n\nX = made()\n",
            "def made():\n    return made()\n\n\nX = made()\n",
            "def made():\n    return 1\n\n\nmade = alive\nX = made()\n",
            "def made(alive):\n    return alive()\n\n\nX = made(lambda: OtherTest)\n",
            "X = type('X', (Base,), {})\n",
            "X = Plain() + 1\n",
            "Y = Plain()\nX = Y | 1\n",
            "class Maker:\n    def __new__(cls):\n        return OtherTest\n\n\nX = Maker()\n",
            "class Maker(type):\n    pass\n\n\nX = Maker('X', (Base,), {})\n",
            f"from {MO} import OtherTest as X\n",
            f"from {MO} import gone as X\n",
            "from gate.zz.gone import X\n",
            f"from {MS} import X\n",
        ):
            with self.subTest(text):
                self.assertFalse(self.free(text))


class DeclaredValueTest(unittest.TestCase):
    """A constant's whole value is a call of one plain def that declares a plain value, which the def's body does not
    show, and nothing the call reaches names a class that holds a test."""

    MADE = "def made(x) -> str:\n    return x.isoformat()\n"
    CALL = f"from {MO} import made\n\nX = made(1)\n"

    def declared(self, made: str, text: str = CALL) -> bool:
        index = rename_scopes.index_modules({S: text, "gate/zz/tests/support_b.py": f"{OTHER}\n\n{made}"})
        statement = index[MS].tree.body[-1]
        return rename_brings.Brings(index).is_declared_value(MS, statement)

    def test_a_plain_declaration_is_trusted(self) -> None:
        for kind in ("str", "bytes", "int", "float", "bool", "None"):
            self.assertTrue(self.declared(self.MADE.replace("str", kind)), kind)
        for text in (
            f"from {MO} import made as m\n\nX = m(1)\n",
            "from gate.zz.tests import support_b\n\nX = support_b.made(1)\n",
            f"from {MO} import made\n\nX: object = made(1)\n",
            f"{self.MADE}\n\nX = made(1)\n",
        ):
            self.assertTrue(self.declared(self.MADE, text), text)

    def test_any_other_function_is_not(self) -> None:
        for made in (
            self.MADE.replace(" -> str", ""),
            *(self.MADE.replace("str", kind) for kind in ("type", '"str"', "str | None", "object", "x.str", "list")),
            f"@alive\n{self.MADE}",
            f"async {self.MADE}",
            self.MADE.replace("return", "yield"),
            self.MADE.replace("return x", "return (yield)"),
            self.MADE.replace("made(x)", "made[str](x)"),
            f"{self.MADE}\n\ndef made(x):\n    return 1\n",
            f"{self.MADE}\n\nmade = alive\n",
            f"{self.MADE}\n\ndel made\n",
            f"{self.MADE}\n\ndef other():\n    global made\n    made = alive\n",
            f"from os import *\n\n\n{self.MADE}",
            f"if alive:\n    {self.MADE.replace(chr(10), chr(10) + '    ')}",
            f"str = alive\n\n\n{self.MADE}",
            f"from os import sep as str\n\n\n{self.MADE}",
            f"{self.MADE}\n\nclass str:\n    pass\n",
            "class made:\n    def __init__(self, x) -> None:\n        pass\n",
            "made = alive\n",
        ):
            with self.subTest(made):
                self.assertFalse(self.declared(made))

    def test_a_declaration_is_not_trusted_where_the_call_reaches_a_class_with_a_test(self) -> None:
        """Whatever the def does with such a class, it may give it; a class that holds no test it may."""
        local = "class Local(unittest.TestCase):\n        def test_m(self):\n            pass\n\n    return Local"
        forms = {
            "it gives the class": ("return @", ""),
            "one of two returns gives it": ("if x:\n        return 'a'\n    return @", ""),
            "a local name holds it": ("kind = @\n    return kind", ""),
            "a helper gives it": ("return kinds()[0]", "def kinds():\n    return [@]\n"),
            "a constant holds it": ("return KINDS[x]", "KINDS = {1: @}\n"),
            "a fixture class holds it": ("return Box.kind", "class Box:\n    kind = @\n"),
            "a lambda gives it": ("return (lambda: @)()", ""),
        }
        for what, (body, beside) in forms.items():
            made = self.MADE.replace("return x.isoformat()", body) + (f"\n\n{beside}" if beside else "")
            with self.subTest(what):
                self.assertFalse(self.declared(made.replace("@", "OtherTest")))
                self.assertTrue(self.declared(made.replace("@", "Other")))
        self.assertFalse(self.declared(self.MADE.replace("return x.isoformat()", local)))
        text = self.CALL.replace("import made", "import Other, OtherTest, made")
        self.assertFalse(self.declared(self.MADE, text.replace("made(1)", "made(OtherTest)")))
        self.assertTrue(self.declared(self.MADE, text.replace("made(1)", "made(Other)")))

    def test_any_other_statement_is_not(self) -> None:
        for text in (
            self.CALL.replace("made(1)", "made(1) or made"),
            self.CALL.replace("made(1)", "made(1).join"),
            self.CALL.replace("made(1)", "(made(1),)"),
            self.CALL.replace("made(1)", "(Y := made(1))"),
            self.CALL.replace("X =", "X, ="),
            self.CALL.replace("X =", "X = Y ="),
            self.CALL.replace("X =", "X +="),
            self.CALL.replace("made(1)", "made"),
            self.CALL.replace("\n\nX", "\nmade = alive\n\nX"),
            self.CALL.replace("\n\nX", "\nfrom os import getcwd as made\n\nX"),
            self.CALL.replace("made(1)", "len(made(1))"),
            "X = len('a')\n",
            f"from {MO} import Other\n\nX = Other.made(1)\n",
            f"{self.MADE}\n\nclass X:\n    pass\n",
        ):
            with self.subTest(text):
                self.assertFalse(self.declared(self.MADE, text))


class ImporterTest(unittest.TestCase):
    """A module's own import of a name: what it brings to that module."""

    def free(self, path: str, text: str) -> bool:
        index = rename_scopes.index_modules({path: text, "gate/zz/tests/support_b.py": OTHER})
        return rename_brings.Brings(index).name_is_free(rename_scopes.module_of_path(path), "OtherTest")

    def test_only_a_test_module_is_brought_a_test(self) -> None:
        statement = f"from {MO} import OtherTest\n"
        self.assertFalse(self.free("gate/zz/tests/test_a.py", statement))
        self.assertTrue(self.free(S, statement))

    def test_a_name_the_module_deletes_is_never_loaded(self) -> None:
        statement = f"from {MO} import OtherTest\n\n\nclass ATest(OtherTest):\n    pass\n"
        self.assertFalse(self.free("gate/zz/tests/test_a.py", statement))
        gone = statement + "\n\ndel OtherTest\n"
        self.assertTrue(self.free("gate/zz/tests/test_a.py", gone))
        self.assertFalse(self.free("gate/zz/tests/test_a.py", gone + f"\n\nfrom {MO} import OtherTest\n"))


if __name__ == "__main__":
    unittest.main()
