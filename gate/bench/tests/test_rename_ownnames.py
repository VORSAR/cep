"""gate/bench/rename_ownnames.py: which of its own names a class body reads before it has bound them."""

import ast
import unittest

from gate.bench import rename_ownnames

# Class bodies that bind x and read it once where `got` is made, by what the read finds: the module's x, since the body
# has not bound its own yet; its own; or the one or the other, as a block or a walrus ran.
MODULES = {
    "nothing above": ("got = x", "x = 1"),
    "its own value": ("got = x = x",),
    "only declared above": ("x: object", "got = x", "x = 1"),
    "deleted above": ("x = 1", "del x", "got = x"),
    "a def's default": ("def x(self, n=x):\n        return n", "got = x(None)"),
    "a def's decorator": ("@x\n    def x(self):\n        return 1",),
    "a class's base": ("class x(x):\n        pass",),
    "a lambda's default": ("got = (lambda n=x: n)()", "x = 1"),
    "a generator's first iterable": ("got = ''.join(c for c in x)", "x = 1"),
}
CLASSES = {
    "an assignment above": ("x = 1", "got = x"),
    "declared with a value": ("x: object = 1", "got = x"),
    "deleted and bound again": ("x = 1", "del x", "x = 1", "got = x"),
    "a local of a method is deleted above": ("x = 1", "def m(self, x):\n        del x", "got = x"),
    "a def above": ("def x(self):\n        return 1", "got = x(None)"),
    "a tuple's target": ("x, y = 1, 1", "got = x"),
    "an import above": ("import os as x", "got = x"),
    "a comprehension's first iterable": ("x = '1'", "got = ''.join([c for c in x])"),
}
EITHERS = {
    "a walrus above": ("y = (x := 1)", "got = x"),
    "a walrus beside it": ("got = (x, x := 1)[0]",),
    "a block": ("if y:\n        x = 1", "got = x"),
    "a del in a block": ("x = 1", "if y:\n        del x", "got = x"),
    "a loop's name": ("for x in (1,):\n        pass", "got = x"),
}


class ClassReads(unittest.TestCase):
    def _reads(self, text: str) -> list[tuple[str, bool]]:
        cls = next(node for node in ast.walk(ast.parse(text)) if isinstance(node, ast.ClassDef))
        return [(read.id, is_certain) for read, is_certain in rename_ownnames.class_reads(cls)]

    def test_each_read_is_the_one_python_makes(self) -> None:
        for bodies, want in ((MODULES, [("x", True)]), (CLASSES, []), (EITHERS, [("x", False)])):
            for name, lines in bodies.items():
                with self.subTest(name):
                    self.assertEqual(self._reads("class T:\n" + "".join(f"    {line}\n" for line in lines)), want)

    def test_an_addition_reads_the_modules_name_and_binds_the_classs(self) -> None:
        self.assertEqual(self._reads("class T:\n    x += 1\n    y = x\n"), [("x", False)])

    def test_what_does_not_see_the_class_is_no_read_of_it(self) -> None:
        for line in ("y = [x for _ in (1,)]", "y = lambda: x", "y: x", "type Y = x", "def m(self):\n        return x"):
            with self.subTest(line):
                self.assertEqual(self._reads(f"class T:\n    {line}\n    x = 1\n"), [])
