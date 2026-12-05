"""The testimports row: no test module imports another test module; shared test code lives in a support module.

A test module is one whose name's last dotted part (or a file's name, without `.py`) matches `test_\\w*`. For each
listed Python file the row parses the source and names every import of one, in these forms:

- `import a.b.test_x` and `import a.b.test_x as y` (form `import`);
- `from a.b.test_x import Y` (form `from-module`);
- `from a.b import test_x` and `from a.b import test_x as y`, an imported name matching (form `from-name`);
- `from .test_x import Y` and `from . import test_x`, at any number of dots (form `relative`);
- `importlib.import_module(<c>)` and `__import__(<c>)` (forms `import_module`, `__import__`),
  `importlib.util.spec_from_file_location(_, <c>)` and `importlib.machinery.SourceFileLoader(_, <c>)` (form `loader`),
  `runpy.run_path(<c>)` and `runpy.run_module(<c>)` (form `runpy`), where <c> is a constant: a string, a `+` of
  constants, or an f-string of constants.

A support module importing a test module is the same failure; its path shows which it is. An import whose name is
computed when it runs (`importlib.import_module(".".join(parts))`) is not judged: the row reads source, and what such
a call names is known only at run time. A check that every id of a list resolves to a module is not borrowing.

Each hit is a failure line `<path>:<line>: <form> imports the test module <target>; borrow from a support module`,
the target as written (a relative one with its dots, a folded constant as its value). A file that does not parse is
`<path>: does not parse: <msg> (line <n>)`, and one that cannot be read `<path>: cannot be read: <why>`. The lines are
sorted; GATE_COVERED counts the files read.
"""

import ast
import dataclasses
import os
import re
import sys
import warnings

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))))

from gate.runner import rows

TEST_MODULE = re.compile(r"test_\w*")  # the last dotted part of a test module's name
BORROW = "borrow from a support module"
MODULE, FILE = "module", "file"
# The dynamic forms by the name called: (form, the argument's position, its keyword, whether it names a module or a
# file). Matched on the last part of the callee, so `importlib.import_module` and an imported `import_module` agree.
CALLS = {
    "import_module": ("import_module", 0, "name", MODULE),
    "__import__": ("__import__", 0, "name", MODULE),
    "spec_from_file_location": ("loader", 1, "location", FILE),
    "SourceFileLoader": ("loader", 1, "path", FILE),
    "run_path": ("runpy", 0, "path_name", FILE),
    "run_module": ("runpy", 0, "mod_name", MODULE),
}


@dataclasses.dataclass(frozen=True, order=True)
class TestImport:
    line: int
    form: str  # "import", "from-module", "from-name", "relative", "import_module", "__import__", "loader", "runpy"
    target: str  # the dotted name or path as written (relative: with its dots)


def is_test_module(dotted: str) -> bool:
    return TEST_MODULE.fullmatch(dotted.rpartition(".")[2]) is not None


def is_test_file(path: str) -> bool:
    name = path.replace("\\", "/").rpartition("/")[2]
    return name.endswith(".py") and TEST_MODULE.fullmatch(name.removesuffix(".py")) is not None


def constant_text(node: ast.expr) -> str | None:
    """The value of a string constant, a `+` of them, or an f-string of them; None for anything computed."""
    match node:
        case ast.Constant(value=str() as value):
            return value
        case ast.BinOp(left=left, op=ast.Add(), right=right):
            first, second = constant_text(left), constant_text(right)
            return None if first is None or second is None else first + second
        case ast.JoinedStr(values=values):
            parts = []
            for value in values:
                if isinstance(value, ast.FormattedValue):
                    if value.conversion != -1 or value.format_spec is not None:
                        return None
                    value = value.value
                part = constant_text(value)
                if part is None:
                    return None
                parts.append(part)
            return "".join(parts)
    return None


def _argument(call: ast.Call, position: int, keyword: str) -> ast.expr | None:
    if len(call.args) > position and not any(isinstance(a, ast.Starred) for a in call.args[: position + 1]):
        return call.args[position]
    return next((k.value for k in call.keywords if k.arg == keyword), None)


def _called(call: ast.Call) -> str:
    match call.func:
        case ast.Name(id=name) | ast.Attribute(attr=name):
            return name
    return ""


def _dynamic(call: ast.Call) -> TestImport | None:
    spec = CALLS.get(_called(call))
    if spec is None:
        return None
    form, position, keyword, kind = spec
    argument = _argument(call, position, keyword)
    target = None if argument is None else constant_text(argument)
    if target is None:
        return None
    named = is_test_module(target) if kind == MODULE else is_test_file(target)
    return TestImport(call.lineno, form, target) if named else None


def _imports(node: ast.AST) -> list[TestImport]:
    match node:
        case ast.Import(names=names):
            return [TestImport(node.lineno, "import", a.name) for a in names if is_test_module(a.name)]
        case ast.ImportFrom(module=module, names=names, level=level):
            dots = "." * level
            form = "relative" if level else "from-module"
            if module is not None and is_test_module(module):
                return [TestImport(node.lineno, form, dots + module)]
            prefix = dots + (f"{module}." if module else "")
            form = "relative" if level else "from-name"
            return [TestImport(node.lineno, form, prefix + a.name) for a in names if is_test_module(a.name)]
        case ast.Call():
            found = _dynamic(node)
            return [] if found is None else [found]
    return []


def test_imports(path: str, text: str) -> list[TestImport]:
    """Every import of a test module in `text`, sorted by line; a SyntaxError when it does not parse."""
    with warnings.catch_warnings():
        warnings.simplefilter("ignore", SyntaxWarning)  # an escape warning says nothing about an import
        tree = ast.parse(text, filename=path)
    return sorted(found for node in ast.walk(tree) for found in _imports(node))


def failure_lines(path: str, text: str) -> list[str]:
    """One line per import of a test module in `text`, or the one line saying it does not parse."""
    try:
        found = test_imports(path, text)
    except SyntaxError as e:
        return [f"{path}: does not parse: {e.msg} (line {e.lineno or 0})"]
    return [f"{path}:{t.line}: {t.form} imports the test module {t.target}; {BORROW}" for t in found]


def main(argv: list[str]) -> int:
    rows.start()
    lines: list[str] = []
    read = 0
    for path in sorted(rows.show(p) for p in rows.read_list(argv[1])):
        try:
            text = rows.read_text(path)
        except OSError as e:
            lines.append(f"{path}: cannot be read: {e.strerror}")
            continue
        read += 1
        lines += failure_lines(path, text)
    rows.covered(read)
    return rows.finish(sorted(lines))


if __name__ == "__main__":
    sys.exit(main(sys.argv))
