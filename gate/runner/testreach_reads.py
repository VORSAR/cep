"""The reach rule's clauses 1, 2, 3, 6 and 8 over one file: how it reaches test code, or could look it up
(gate/runner/testreach.py). `Reach.uses` is the one resolver: it gives each occurrence of a test module as a Read or as
a Finding, and as nothing else."""

import ast
import dataclasses
import re
import sys
from collections.abc import Collection, Iterator

from gate.runner.testreach_files import (
    DEFINITIONS,
    FINDERS,
    FINDERS_ALLOWED,
    FUNCTIONS,
    HOLDERS,
    HOLDERS_ALLOWED,
    INIT,
    MAIN_TEST,
    WALKED,
    File,
    Finding,
    Tree,
    argument_of,
    chain_of,
    constant_head,
    constant_text,
    is_dunder,
    within,
    words,
)

NAMESPACES = frozenset({"__import__", "eval", "exec", "globals", "locals"})
LOOKUPS = (
    *(f"builtins.{name}" for name in sorted(NAMESPACES)),
    "operator.attrgetter",
    "operator.methodcaller",
    "sys.modules",
    "sys.monitoring",
    "sys.setprofile",
    "sys.settrace",
    "threading.setprofile",
    "threading.setprofile_all_threads",
    "threading.settrace",
    "threading.settrace_all_threads",
    "types.CodeType",
    "types.FunctionType",
    "types.LambdaType",
    "typing.ForwardRef",
    "typing.evaluate_forward_ref",
    "typing.get_type_hints",
    "unittest.main",
)
LOOKUP_ATTRIBUTES = words(
    "TestProgram __builtins__ __getattribute__ __globals__ __loader__ __spec__ __subclasses__ ag_frame cr_frame "
    "discover f_back f_builtins f_globals f_locals gi_frame loadTestsFromModule loadTestsFromName "
    "loadTestsFromNames tb_frame"
)
MODULE, FILE, TARGET, OBJECT = "module", "file", "target", "object"
PATCH = "unittest.mock.patch"
# Lookups judged by what they are asked for: (the argument's position, its keyword, what it names).
JUDGED = {
    "importlib.import_module": (0, "name", MODULE),
    "importlib.machinery.SourceFileLoader": (1, "path", FILE),
    "importlib.util.spec_from_file_location": (1, "location", FILE),
    "runpy.run_module": (0, "mod_name", MODULE),
    "runpy.run_path": (0, "path_name", FILE),
    PATCH: (0, "target", TARGET),
    f"{PATCH}.dict": (0, "in_dict", OBJECT),
    f"{PATCH}.multiple": (0, "target", OBJECT),
}
BY_NAME = frozenset({"delattr", "getattr", "hasattr", "setattr"})  # (object, name): the same as `<object>.<name>`
MODULE_NAMES = frozenset({"__cached__", "__doc__", "__file__", "__name__", "__package__", "__path__"})
OWN_ATTRIBUTES = frozenset(
    {"__doc__", "__module__", "_testMethodDoc", "co_filename", "getdoc", "shortDescription", "strclass"}
)
PATH_STEPS = frozenset({"os.path.abspath", "os.path.normpath", "os.path.realpath", "pathlib.Path"})
HOLE = "\0"  # a computed part of a string
_PLACES = re.compile(r"%[sr]|\{\w*(?:![rsa])?\}")  # where `%` and `.format` put a value
_CONTINUED = re.compile(r"\\\n|#[^\n]*")  # a line continued, and a comment
_AS = r"(?:\s+as\s+\w+)?"
_TEXT_FROM = re.compile(rf"\bfrom\s+([\w.\0]+)\s+import\s+\(?\s*(\*|[\w\0]+{_AS}(?:\s*,\s*[\w\0]+{_AS})*)")
_TEXT_IMPORT = re.compile(rf"\bimport\s+([\w.\0]+{_AS}(?:\s*,\s*[\w.\0]+{_AS})*)")
_TEXT_CALL = re.compile(r"\b(?:import_module|__import__|run_module)\(\s*[\"']([\w.\0]+)")


@dataclasses.dataclass(frozen=True, order=True)
class Read:
    """One visible read of a test module's name: a from-import of it, or an attribute of a name an import binds."""

    module: str
    name: str
    path: str
    line: int


def _filled(node: ast.AST) -> tuple[ast.expr, list[ast.expr]] | None:
    """(the pattern, the values put in it) of `"..." % values` and `"...".format(values)`; None for another node."""
    match node:
        case ast.BinOp(left=ast.Constant(value=str()) as left, op=ast.Mod(), right=right):
            return left, right.elts if isinstance(right, ast.Tuple) else [right]
        case ast.Call(func=ast.Attribute(value=ast.Constant(value=str()) as pattern, attr="format"), args=args):
            return pattern, args
    return None


class Reach:
    """Clauses 1, 2, 3, 6 and 8 over one file. `uses` is the one resolver of reads: `findings` takes its Findings and
    `visible_reads` its Reads."""

    def __init__(self, tree: Tree, file: File) -> None:
        self.tree, self.file = tree, file
        self.modules: dict[str, set[str]] = {}  # a local name -> the test modules an import binds it to
        for name, targets in file.names.items():
            if found := targets & tree.tests:
                self.modules[name] = found

    def finding(self, node: ast.AST, clause: str, text: str, lookup: str = "") -> Finding:
        site = f"{self.file.path}::{self.file.qualname(node)} {lookup}" if lookup else ""
        return Finding(self.file.path, getattr(node, "lineno", 1), clause, text, site)

    def stands_for(self, node: ast.expr) -> set[str]:
        """The canonical names an expression stands for; none when it does not start from an imported name."""
        match node:
            case ast.Name(id=name):
                found = self.file.names.get(name, set())
            case ast.Attribute(value=value, attr=attr):
                base = self.stands_for(value)
                walked = {attr.lstrip("_")} & WALKED
                found = {f"{b}.{attr}" for b in base} if base else walked
            case _:
                return set()
        return set().union(*(self.tree.canonical(f) for f in found))

    # Clauses 1 and 2: the resolver.

    def uses(self) -> Iterator[Finding | Read]:
        for node in self.file.nodes:
            if isinstance(node, (ast.Import, ast.ImportFrom)):
                yield from self._import(node) if self.file.test else self._product_import(node)
            elif isinstance(node, ast.Name) and self.file.test and node.id in self.modules:
                yield from (self._name(node, module) for module in sorted(self.modules[node.id]))

    def _product_import(self, node: ast.Import | ast.ImportFrom) -> Iterator[Finding]:
        if isinstance(node, ast.Import):
            named = [a.name for a in node.names]
        else:
            named = [f"{self.file.source(node)}.{a.name}".removesuffix(".*") for a in node.names]
        for module in sorted({m for m in map(self.tree.is_test_name, named) if m}):
            yield self.finding(node, "1e", f"product code imports the test code {module}")

    def _import(self, node: ast.Import | ast.ImportFrom) -> Iterator[Finding | Read]:
        if isinstance(node, ast.ImportFrom):
            if node.level:
                yield self.finding(node, "1a", "relative import; name the module in full")
                return
            if any(a.name == "*" for a in node.names):
                yield self.finding(node, "1a", f"star import from {node.module}; import each name")
                return
        for name, dotted, alias in self.file.imported(node):
            source = node.module if isinstance(node, ast.ImportFrom) else alias.name
            if dotted in self.tree.tests:
                if self._in_class_body(node):  # an attribute of the class holds the module
                    yield self._as_value(node, name, dotted)
            elif dotted in self.tree.holding:
                text = f"binds the package {dotted}, which holds test code; import the module itself"
                yield self.finding(node, "1b", text)
            elif not self._exists(source):
                yield self.finding(node, "1c", f"{source} is no module the check can see")
            elif isinstance(node, ast.ImportFrom) and source in self.tree.tests | self.tree.packages:
                yield self._read(node, source, alias.name)

    def _in_class_body(self, node: ast.AST) -> bool:
        while not isinstance(node := self.file.parent[node], (ast.Module, *DEFINITIONS)):
            pass
        return isinstance(node, ast.ClassDef)

    def _exists(self, module: str) -> bool:
        root = module.partition(".")[0]
        return module in self.tree.known or (root != "gate" and root in sys.stdlib_module_names)

    def _name(self, node: ast.Name, module: str) -> Finding | Read:
        parent = self.file.parent[node]
        match parent:
            case ast.Attribute(value=value, attr=attr, ctx=ast.Load()) if value is node and not is_dunder(attr):
                return self._read(parent, module, attr)
        return self._as_value(node, node.id, module)

    def _as_value(self, node: ast.AST, name: str, module: str) -> Finding:
        text = f"{name} is the test module {module} used as a value; read its names as {name}.<attribute>"
        return self.finding(node, "2", text)

    def _read(self, node: ast.AST, module: str, name: str) -> Finding | Read:
        """A read of `module`'s `name`: visible when the module binds it, and to no test module or package."""
        file = self.tree.files.get(module)
        targets = file.top.get(name) if file is not None else None
        if not targets:
            return self.finding(node, "1c", f"{module} binds no {name} the check can see")
        for target in sorted(c for t in targets if t for c in self.tree.canonical(t)):
            if target in self.tree.tests | self.tree.holding:
                text = f"{module}.{name} is the test module {target}; import {target} itself"
                return self.finding(node, "1c", text)
        return Read(module, name, self.file.path, node.lineno)

    # Clause 3.

    def lookups(self) -> Iterator[Finding]:
        for node in self.file.nodes:
            for lookup in sorted(set(self._looked_up(node))):
                text = f"{lookup} finds a module or its names at run time; import what is read"
                yield self.finding(node, "3", text, lookup)

    def _looked_up(self, node: ast.AST) -> Iterator[str]:
        parent = self.file.parent.get(node)
        match node:
            case ast.ImportFrom(names=names) if any(a.name == "*" for a in names):
                source = self.file.source(node)
                if within(source, FINDERS | HOLDERS) or source in ("typing", "types", "threading"):
                    yield f"{source}.*"
            case ast.Import() | ast.ImportFrom() if self.file.test and self._in_class_body(node):
                for _, dotted, _ in self.file.imported(node):  # an attribute of the class holds the lookup
                    yield from (f for c in self.tree.canonical(dotted) for f in self._refused(None, None, c))
            case ast.Name(id=name, ctx=ast.Load()) if name in NAMESPACES or (
                is_dunder(name) and name in LOOKUP_ATTRIBUTES
            ):
                yield name
            case ast.Name(id="vars" | "dir" as name, ctx=ast.Load()) if not self._is_parameter(node):
                if not (isinstance(parent, ast.Call) and parent.func is node and (parent.args or parent.keywords)):
                    yield f"{name}()"
            case ast.Name(id="getattr", ctx=ast.Load()) if self.file.test:
                if not (isinstance(parent, ast.Call) and parent.func is node):
                    yield "getattr as a value"  # what is read with it, and off what, is not in sight
            case ast.Attribute(attr=attr) if attr in LOOKUP_ATTRIBUTES:
                yield attr
            case ast.Call() | ast.Subscript():
                yield from self._by_name(node)
            case ast.MatchClass(kwd_attrs=attributes):
                yield from (a for a in attributes if a in LOOKUP_ATTRIBUTES | WALKED)
        inner = isinstance(parent, ast.Attribute) and parent.value is node
        inner = inner or (isinstance(node, ast.Name) and isinstance(node.ctx, ast.Del))  # `del sys` reads nothing
        if isinstance(node, (ast.Name, ast.Attribute)) and not inner:
            for dotted in self.stands_for(node):
                yield from self._refused(node, parent, dotted)

    def _is_parameter(self, node: ast.Name) -> bool:
        scope = self.file.parent.get(node)
        while scope is not None:
            if isinstance(scope, (*FUNCTIONS, ast.Lambda)) and any(
                isinstance(a, ast.arg) and a.arg == node.id for a in ast.walk(scope.args)
            ):
                return True
            scope = self.file.parent.get(scope)
        return False

    def _by_name(self, node: ast.Call | ast.Subscript) -> Iterator[str]:
        """`getattr(o, "name")` and its like are `o.name`. A patch puts a stand-in where a module or a lookup judged
        by its argument was, and finds nothing."""
        patched = isinstance(node, ast.Call) and f"{PATCH}.object" in self.stands_for(node.func)
        for target, name in self._named_attribute(node):
            if name in LOOKUP_ATTRIBUTES:
                yield name
            for dotted in self.stands_for(target):
                for full in self.tree.canonical(f"{dotted}.{name}"):
                    if not (patched and full in {*JUDGED, *FINDERS, *HOLDERS}):
                        yield from self._refused(None, None, full)

    def _named_attribute(self, call: ast.Call | ast.Subscript) -> list[tuple[ast.expr, str]]:
        reader = call.func if isinstance(call, ast.Call) and call.args else None
        read = isinstance(reader, ast.Attribute) and reader.attr in ("get", "pop", "setdefault")
        if isinstance(call, ast.Subscript) or read:  # `vars(o)["name"]`, `o.__dict__.get("name")`
            name, value = constant_text(call.args[0] if read else call.slice), reader.value if read else call.value
            if name is not None and isinstance(value, ast.Attribute) and value.attr == "__dict__":
                return [(value.value, name)]
            if name is not None and isinstance(value, ast.Call) and chain_of(value.func) == "vars" and value.args:
                return [(value.args[0], name)]
            return []
        by_name = isinstance(call.func, ast.Name) and call.func.id in BY_NAME
        if (by_name or f"{PATCH}.object" in self.stands_for(call.func)) and len(call.args) > 1:
            name = constant_text(call.args[1])
            if name is not None and not isinstance(call.args[0], ast.Starred):
                return [(call.args[0], name)]
        return []

    def _refused(self, node: ast.expr | None, parent: ast.AST | None, dotted: str) -> Iterator[str]:
        """What is refused of one canonical name: the lookup's own name, "<module> as a value" for a module."""
        call = parent if isinstance(parent, ast.Call) and parent.func is node else None
        if dotted in JUDGED:
            if call is None or not self._harmless(call, *JUDGED[dotted]):
                yield dotted
            return
        if found := within(dotted, LOOKUPS):
            if not (found == "unittest.main" and node is not None and self.file.in_main_guard(node)):
                yield found
            return
        if found := within(dotted, FINDERS):
            if not within(dotted, FINDERS_ALLOWED) and not self._named_only(node, parent, dotted):
                yield f"{dotted} as a value" if dotted == found else dotted
            return
        holder = within(dotted, HOLDERS)
        if dotted == holder != "":
            if self.file.test and not self._named_only(node, parent, dotted):
                yield f"{dotted} as a value"
        elif (
            holder
            and dotted[len(holder) + 1 :].startswith("_")
            and dotted not in HOLDERS_ALLOWED
            or holder
            and isinstance(node, ast.Name)
            and dotted.rpartition(".")[2] in LOOKUP_ATTRIBUTES
        ):
            yield dotted

    def _named_only(self, node: ast.expr | None, parent: ast.AST | None, dotted: str) -> bool:
        """The module is the object of a `getattr` or `patch.object` with a constant name, which `_by_name` judges."""
        if isinstance(parent, ast.Call):
            return any(target is node for target, _ in self._named_attribute(parent))
        return False

    def _harmless(self, call: ast.Call, position: int, keyword: str, kind: str) -> bool:
        """Whether a judged lookup is asked for something the rule can see is no test code."""
        argument = argument_of(call, position, keyword)
        if argument is None:
            return False
        text, whole = constant_head(argument)
        if kind == OBJECT and not text and not whole:
            return isinstance(argument, ast.Dict) or any(not self._names_test(d) for d in self.stands_for(argument))
        if kind == FILE:
            name = text.rpartition("/")[2]
            test_file = name == INIT or name.removesuffix(".py") in self.tree.stems or name.startswith("test_")
            return whole and name.endswith(".py") and not test_file
        if whole:
            return not self._names_test(text, stands_in=kind == TARGET)
        module, rest = self.tree.module_of(text.rpartition(".")[0])  # the last part may go on
        return module is not None and not module.package and not module.test

    def _names_test(self, text: str, stands_in: bool = False) -> bool:
        """Whether a dotted name given as text names test code, or a lookup; one it cannot read counts. With
        `stands_in`, a product module's name for a module may be replaced: the patch finds nothing."""
        parts = text.split(".")
        if not all(part.isidentifier() for part in parts) or parts[0] in self.tree.stems:
            return True
        if self.tree.is_test_name(text):
            return True  # before what it stands for: a name a test module imported is read from that module
        for dotted in self.tree.canonical(text):
            if stands_in and dotted in FINDERS | HOLDERS and dotted != text:
                continue
            if self.tree.is_test_name(dotted) or dotted in self.tree.holding or any(self._refused(None, None, dotted)):
                return True
        return False

    def given_to_finders(self, finders: Collection[str]) -> Iterator[Finding]:
        """Calls of a product function that looks something up by its argument, with a constant naming test code."""
        for node in self.file.nodes:
            if not isinstance(node, ast.Call):
                continue
            for dotted in sorted(self.stands_for(node.func) & set(finders)):
                for value in (*node.args, *(k.value for k in node.keywords)):
                    text = constant_text(value)
                    if text and (self.tree.is_test_name(text) or text in self.tree.holding):
                        yield self.finding(
                            node, "3", f"{dotted}({text!r}) finds a module at run time; import what is read"
                        )

    # Clause 6.

    def own_names(self) -> Iterator[Finding]:
        for node in self.file.nodes:
            for what in self._own_name(node):
                yield self.finding(node, "6", f"{what} is the module's own name; a moved test would read another")

    def _own_name(self, node: ast.AST) -> Iterator[str]:
        parent = self.file.parent.get(node)
        match node:
            case ast.Name(id="__file__", ctx=ast.Load()):
                if not self._directory_only(node):
                    yield "__file__"
            case ast.Name(id="__name__", ctx=ast.Load()):
                tested = isinstance(parent, ast.Compare) and ast.dump(parent) == MAIN_TEST
                if not (tested and self.file.in_main_guard(node)):
                    yield "__name__"
            case ast.Name(id=name, ctx=ast.Load()) if name in MODULE_NAMES:
                yield name
            case ast.Attribute(attr=attr) if attr in OWN_ATTRIBUTES:
                yield attr
            case ast.Attribute(value=value, attr="id", ctx=ast.Load()):
                called = isinstance(parent, ast.Call) and parent.func is node and not parent.args
                if called or (isinstance(value, ast.Name) and value.id == "self"):
                    yield "id()"
            case ast.Call():
                yield from (name for _, name in self._named_attribute(node) if name in OWN_ATTRIBUTES)
                by_name = self._named_attribute(node) if chain_of(node.func) == "getattr" else []
                if any(name == "id" and chain_of(target) == "self" for target, name in by_name):
                    yield "id()"

    def _directory_only(self, node: ast.expr) -> bool:
        """`__file__`, made absolute or a Path at most, is read for its directory alone."""
        while True:
            parent = self.file.parent.get(node)
            match parent:
                case ast.Attribute(attr="parent" | "parents"):
                    return True
                case ast.Attribute(attr="resolve" | "absolute"):
                    node = parent
                case ast.Call(func=func) if func is node:
                    node = parent
                case ast.Call(func=func, args=[only]) if only is node:
                    if "os.path.dirname" in self.stands_for(func):
                        return True
                    if not self.stands_for(func) & PATH_STEPS:
                        return False
                    node = parent
                case _:
                    return False

    # Clause 8.

    def strings(self) -> Iterator[Finding]:
        for node in self.file.nodes:
            parent = self.file.parent.get(node)
            joined = isinstance(parent, (ast.JoinedStr, ast.FormattedValue)) or self._is_sum(parent)
            if joined or not (isinstance(node, (ast.Constant, ast.JoinedStr)) or self._is_sum(node) or _filled(node)):
                continue
            for module in sorted(self._imports_in(self._text(node))):
                why = "a moved name would break the program it holds"
                text = f"{self._shown(node, module)} imports the test module {module}; {why}"
                yield self.finding(node, "8", text)

    @staticmethod
    def _is_sum(node: ast.AST | None) -> bool:
        return isinstance(node, ast.BinOp) and isinstance(node.op, ast.Add)

    def _shown(self, node: ast.AST, module: str) -> str:
        """The string's line that imports the module, cut short."""
        lines = [line.strip() for line in self._text(node).splitlines() if line.strip()]
        line = next((line for line in lines if module in self._imports_in(line)), lines[0]).replace(HOLE, "{}")
        return repr(line if len(line) <= 80 else line[:77] + "...")

    def _text(self, node: ast.AST) -> str:
        """The string's text with each computed part a HOLE; "" for a value that is no string."""
        match node:
            case ast.Constant(value=str() as value):
                return value
            case ast.Constant(value=bytes() as value):
                return value.decode("utf-8", errors="replace")
            case ast.BinOp() | ast.Call() if (parts := _filled(node)) is not None:
                given = iter([self._text(part) or HOLE for part in parts[1]])
                return _PLACES.sub(lambda _: next(given, HOLE), self._text(parts[0]))
            case ast.BinOp(left=left, right=right) if self._is_sum(node):
                return self._text(left) + self._text(right)
            case ast.JoinedStr(values=values):
                return "".join(map(self._text, values))
            case ast.FormattedValue(value=value):
                return self._text(value) or HOLE
            case ast.Constant():
                return ""
            case ast.Name(id=name):  # a constant of the module's own
                values = self.file.values.get(name, [])
                if len(values) == 1 and isinstance(values[0], ast.Constant):
                    return self._text(values[0]) or HOLE
        return HOLE

    def _imports_in(self, text: str) -> set[str]:
        if "import" not in text and "run_module" not in text:
            return set()
        text = _CONTINUED.sub(" ", text)
        named = [m.group(1) for m in _TEXT_CALL.finditer(text)]
        for found in _TEXT_IMPORT.finditer(text):
            named += [item.split()[0] for item in found.group(1).split(",") if item.split()]
        for found in _TEXT_FROM.finditer(text):
            items = [item.split()[0] for item in found.group(2).split(",") if item.split()]
            named += [found.group(1), *(f"{found.group(1)}.{item}" for item in items)]
        return {module for name in named for module in self._named_in(name)}

    def _named_in(self, name: str) -> set[str]:
        """The test module a dotted name in a program names; for a computed name, the first one it may name."""
        head, hole, _ = name.partition(HOLE)
        if not hole:
            found = within(name, self.tree.tests)
            return {found} if found else set()
        in_tests = head.rpartition(".")[0] in self.tree.packages
        return set(sorted(m for m in self.tree.tests if in_tests and m.startswith(head))[:1])
