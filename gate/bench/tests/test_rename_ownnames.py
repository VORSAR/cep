"""gate/bench/rename_ownnames.py: which of its own names a class body reads before it has bound them. Python itself
gives each expected value: the class body runs inside a function, with a module's name around both."""

import ast
import unittest

from gate.bench import rename_ownnames

# The last line of a class body, where `got` takes what the body reads under `x`.
MODULE, CLASS = "the module's", "the class's"
BODIES = {
    "nothing above": ("got = x", "x = CLASS"),
    "an assignment above": ("x = CLASS", "got = x"),
    "its own value": ("got = x = x", "x = CLASS"),
    "its value after another": ("x = CLASS", "x = x", "got = x"),
    "only declared above": ("x: object", "got = x", "x = CLASS"),
    "declared with a value": ("x: object = CLASS", "got = x"),
    "deleted above": ("x = CLASS", "del x", "got = x"),
    "deleted and bound again": ("x = CLASS", "del x", "x = CLASS", "got = x"),
    "a local of a method is deleted above": ("x = CLASS", "def m(self, x):\n        del x", "got = x"),
    "a def's default": ("def x(self, n=x):\n        return n", "got = x(None)"),
    "a def above": ("def x(self):\n        return CLASS", "got = x(None)"),
    "a lambda's default": ("got = (lambda n=x: n)()", "x = CLASS"),
    "a tuple's target": ("x, y = CLASS, 1", "got = x"),
    "a comprehension's first iterable": ("x = CLASS", "got = ''.join([c for c in x])"),
    "a generator's first iterable": ("got = ''.join(c for c in x)", "x = CLASS"),
    "a walrus above": ("y = (x := CLASS)", "got = x"),
    "a walrus beside it": ("got = (x, x := CLASS)[0]",),
    "a block that runs": ("if CLASS:\n        x = CLASS", "got = x"),
    "a block that does not": ("if not CLASS:\n        x = CLASS", "got = x"),
    "a del in a block that does not run": ("x = CLASS", "if not CLASS:\n        del x", "got = x"),
    "a loop's name": ("for x in (CLASS,):\n        pass", "got = x"),
}
MAY_BE_EITHER = {
    "a walrus above",
    "a walrus beside it",
    "a block that runs",
    "a block that does not",
    "a del in a block that does not run",
    "a loop's name",
}


class ClassReads(unittest.TestCase):
    def _reads(self, text: str) -> list[tuple[str, bool]]:
        cls = next(node for node in ast.walk(ast.parse(text)) if isinstance(node, ast.ClassDef))
        return [(read.id, is_certain) for read, is_certain in rename_ownnames.class_reads(cls)]

    def test_each_read_is_the_one_python_makes(self) -> None:
        for name, lines in BODIES.items():
            with self.subTest(name):
                body = "".join(f"        {line.replace(chr(10), chr(10) + '    ')}\n" for line in lines)
                text = f"x = {MODULE!r}\nCLASS = {CLASS!r}\n\ndef around():\n    x = 'the function\\'s'\n    class T:\n"
                text += f"{body}    return T.got\n"
                namespace: dict[str, object] = {}
                exec(compile(text, name, "exec"), namespace)
                got = namespace["around"]()
                read = ("x", True) in self._reads(text)
                if name in MAY_BE_EITHER:
                    self.assertEqual(self._reads(text), [("x", False)])
                else:
                    self.assertEqual(MODULE if read else CLASS, got)

    def test_an_addition_reads_the_modules_name_and_binds_the_classs(self) -> None:
        self.assertEqual(self._reads("class T:\n    x += 1\n    y = x\n"), [("x", False)])

    def test_what_does_not_see_the_class_is_no_read_of_it(self) -> None:
        for line in ("y = [x for _ in (1,)]", "y = lambda: x", "y: x", "type Y = x", "def m(self):\n        return x"):
            with self.subTest(line):
                self.assertEqual(self._reads(f"class T:\n    {line}\n    x = 1\n"), [])
