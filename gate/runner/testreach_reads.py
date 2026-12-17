"""The reach rule's clauses 1, 2, 3, 6 and 8 over one file: how it reaches test code, or could look it up
(gate/runner/testreach.py). `Reach.uses` is the one resolver: it gives each occurrence of a test module as a Read or as
a Finding, and as nothing else."""

import ast
import dataclasses
import functools
import re
import sys
from collections import defaultdict
from collections.abc import Collection, Iterable, Iterator

from gate.runner.testreach_files import (
    COMPREHENSIONS,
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
    Scope,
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
# Functions whose lookup the list allows, each with what its reason names: (the argument's position, its keyword, what
# it may be given). A waiver covers the function whatever it is asked for, so each call is judged here.
STANDARD, LISTED_IDS = "standard-library names only", "the ids of gate/timing.json only"
HOOK_FILES = (".githooks/pre-commit", "gate/run.py")
ASKED: dict[str, tuple[int, str, str | tuple[str, ...]]] = {
    "gate.bench.rename_scopes.import_isolated": (0, "name", STANDARD),
    "gate.hooks.tests.test_launcher.load": (0, "path", HOOK_FILES),
    "gate.runner.tests.test_timing._resolves": (0, "dotted", LISTED_IDS),
}
GUARD = "gate.bench.rename_scopes.importable_stdlib"  # lets only a standard module's name through
TIMING_LIST = ("gate.runner.timing.load", "os.path.join(support.REPO, timing.PATH)")  # the call that reads the ids
BY_NAME = frozenset({"delattr", "getattr", "hasattr", "setattr"})  # (object, name): the same as `<object>.<name>`
MODULE_NAMES = frozenset({"__cached__", "__doc__", "__file__", "__name__", "__package__", "__path__"})
OWN_ATTRIBUTES = frozenset(
    {"__doc__", "__module__", "_testMethodDoc", "co_filename", "getdoc", "shortDescription", "strclass"}
)
PATH_STEPS = frozenset({"os.path.abspath", "os.path.normpath", "os.path.realpath", "pathlib.Path"})
DISCOVERY = "unittest looks for tests in a child process and runs each module it finds; name the module it runs"
HOLE = "\0"  # a computed part of a string
_PLACES = re.compile(r"%[sr]|\{\w*(?:![rsa])?\}")  # where `%` and `.format` put a value
_CONTINUED = re.compile(r"\\\n|#[^\n]*")  # a line continued, and a comment
_AS = r"(?:\s+as\s+\w+)?"
_TEXT_FROM = re.compile(rf"\bfrom\s+([\w.\0]+)\s+import\s+\(?\s*(\*|[\w\0]+{_AS}(?:\s*,\s*[\w\0]+{_AS})*)")
_TEXT_IMPORT = re.compile(rf"\bimport\s+([\w.\0]+{_AS}(?:\s*,\s*[\w.\0]+{_AS})*)")
_TEXT_RUN = re.compile(r"(?:^|\s)-m\s+(?:unittest\s+(?:-\S+\s+)*)?([\w.\0]+)")
_TEXT_DISCOVERS = re.compile(
    r"(?:^|[\s/])python[\d.]*\s(?:[^\n]*\s)?-m\s*unittest(?:\s+-k\s*\S+|\s+-\S+)*\s*(?:$|[;&|\n]|\s[dD]iscover\b)"
)
# A text that starts the interpreter: its path, its version's name or a shell's line; `python` alone is a tool's name.
_PYTHON = re.compile(r"(?:\S*/python[\d.]*|python\d[\d.]*)(?:\s|$)|python\s+(?:-|\S*[/.])")
_NAMED = re.compile(r"[\w.\0]+(?:[/\w.\0-]*\.py\b)?|/[/\w.\0-]*\.py\b")  # the dotted names and the files in a text
_TEXT_CALL = re.compile(r"\b(?:import_module|__import__|run_module)\(\s*[\"']([\w.\0]+)")
# A function that puts what it is given in a command that starts Python -> each parameter that ends there, and the
# positions of a call's arguments it takes.
type Starters = dict[str, set[tuple[str, range]]]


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


def _is_read(node: ast.Name | ast.Attribute) -> bool:
    return isinstance(node.ctx, ast.Load)


def _is_spread_display(node: ast.expr) -> bool:
    """`*[a, b]` in a call or a display: its items stand where it does."""
    return isinstance(node, ast.Starred) and isinstance(node.value, (ast.List, ast.Tuple))


def _begins(scope: Scope, node: ast.expr, name: str) -> bool:
    """Whether an expression is a name's text, or its beginning up to a dot: `name`, `name.partition(".")[0]`, and
    `parts[0]` or `".".join(parts[:k])` after `parts = name.split(".")`; through a local name given nothing else."""
    match node:
        case ast.Name(id=same) if same == name:
            return True
        case ast.Name():
            values = _given_once(scope, node)
            return bool(values) and all(_begins(scope, value, name) for value in values)
        case ast.Subscript(value=parts, slice=ast.Constant(value=0)):
            return _is_split(scope, parts, name)
        case ast.Call(
            func=ast.Attribute(value=ast.Constant(value="."), attr="join"),
            args=[ast.Subscript(value=parts, slice=ast.Slice(lower=None, step=None))],
        ):
            return _is_split(scope, parts, name)
    return False


def _is_split(scope: Scope, node: ast.expr, name: str) -> bool:
    """The parts of what `_begins` takes, split at its dots."""
    match node:
        case ast.Name():
            values = _given_once(scope, node)
            return bool(values) and all(_is_split(scope, value, name) for value in values)
        case ast.Call(
            func=ast.Attribute(value=value, attr="split" | "partition" | "rpartition"),
            args=[ast.Constant(value="."), *_],
        ):
            return _begins(scope, value, name)
    return False


def _given_once(scope: Scope, node: ast.Name) -> list[ast.expr]:
    """What a local name is given, when that is one value and nothing is put in it; none otherwise."""
    known = not scope.holds.get(node.id) and node.id not in scope.parameters | scope.unknown | scope.nested
    match scope.assigned.get(node.id, []):
        case [(value, False)] if known:
            return [value]
    return []


class Reach:
    """Clauses 1, 2, 3, 6 and 8 over one file. `uses` is the one resolver of reads: `findings` takes its Findings and
    `visible_reads` its Reads."""

    def __init__(self, tree: Tree, file: File) -> None:
        self.tree, self.file = tree, file
        self.modules: dict[str, set[str]] = {}  # a local name -> the test modules an import binds it to
        for name, targets in file.names.items():
            if found := targets & tree.tests:
                self.modules[name] = found
        self._stood: dict[ast.expr, set[str]] = {}
        self._scopes: dict[ast.AST, Scope] = {}
        self.kept: dict[str, list[ast.expr]] = defaultdict(list)  # an attribute of a class or an instance -> its values
        for node in file.nodes:
            if isinstance(node, ast.Assign) or (isinstance(node, ast.AnnAssign) and node.value is not None):
                in_class = isinstance(file.parent[node], ast.ClassDef)
                for target in node.targets if isinstance(node, ast.Assign) else [node.target]:
                    if isinstance(target, ast.Attribute) or (in_class and isinstance(target, ast.Name)):
                        self.kept[chain_of(target).rpartition(".")[2]].append(node.value)

    def finding(self, node: ast.AST, clause: str, text: str, lookup: str = "") -> Finding:
        site = f"{self.file.path}::{self.file.qualname(node)} {lookup}" if lookup else ""
        return Finding(self.file.path, getattr(node, "lineno", 1), clause, text, site)

    def stands_for(self, node: ast.expr) -> set[str]:
        """The canonical names an expression stands for; none when it does not start from an imported name."""
        if node not in self._stood:
            self._stood[node] = self._stands_for(node)
        return self._stood[node]

    def _stands_for(self, node: ast.expr) -> set[str]:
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

    def scope(self, function: ast.AST) -> Scope:
        """The scope of a function of the file."""
        if function not in self._scopes:
            self._scopes[function] = Scope(self.file, function)
        return self._scopes[function]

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

    def asked(self) -> Iterator[Finding]:
        """Each use of a function of ASKED that gives it what the list's reason does not name, or that is no call."""
        for node in self.file.nodes:
            for dotted, call in self._asks(node):
                position, keyword, kind = ASKED[dotted]
                argument = argument_of(call, position, keyword) if call is not None else None
                if argument is None or not self._is_covered(call, argument, kind):
                    shown = ast.unparse(argument)[:60] if argument is not None else "no name in sight"
                    covers = kind if isinstance(kind, str) else f"{' and '.join(kind)} only"
                    text = f"{dotted} is given {shown}, which its exception does not cover: {covers}"
                    yield self.finding(node, "3", text)

    def _asks(self, node: ast.AST) -> Iterator[tuple[str, ast.Call | None]]:
        """(a function of ASKED a node names, the call it is the function of; None when it is a value)."""
        if isinstance(node, ast.Call) and f"{PATCH}.object" not in self.stands_for(node.func):
            for target, name in self._named_attribute(node):
                yield from ((f"{d}.{name}", None) for d in sorted(self.stands_for(target)) if f"{d}.{name}" in ASKED)
        if not isinstance(node, (ast.Name, ast.Attribute)) or not isinstance(node.ctx, ast.Load):
            return
        named = self.stands_for(node)
        if isinstance(node, ast.Name) and node.id in self.file.defs:
            named = named | {f"{self.file.module}.{node.id}"}
        parent = self.file.parent[node]
        call = parent if isinstance(parent, ast.Call) and parent.func is node else None
        yield from ((dotted, call) for dotted in sorted(named & ASKED.keys()))

    def _is_covered(self, call: ast.Call, argument: ast.expr, kind: str | tuple[str, ...]) -> bool:
        if kind == LISTED_IDS:
            return self._is_listed_id(call, argument)
        if kind != STANDARD:
            return self._path_end(argument) in kind
        text = constant_text(argument)
        if text is not None:
            return text.partition(".")[0] != "gate" and not self._names_test(text)
        return not self.file.test and self._is_guarded(call, argument)

    def _path_end(self, node: ast.expr) -> str:
        """The constant parts a path ends with, joined; through a name the file binds once, at its top level."""
        match node:
            case ast.Name(id=name):
                values = self.file.values.get(name, [])
                is_once = len(values) == 1 and values[0] is not None and self._bindings_of(name) == 1
                return self._path_end(values[0]) if is_once else ""
            case ast.Call(func=func, args=[_, *parts], keywords=[]) if "os.path.join" in self.stands_for(func):
                texts = [constant_text(part) for part in parts]
                return "/".join(texts) if None not in texts else ""
        return constant_text(node) or ""

    def _bindings_of(self, name: str) -> int:
        """How many times any scope of the file may bind a name, in any form."""
        stored = sum(isinstance(n, ast.Name) and n.id == name and not _is_read(n) for n in self.file.nodes)
        fields = ("arg", "asname", "name", "rest")  # a parameter's, an import's, a def's and a pattern's
        return stored + sum(any(getattr(n, field, None) == name for field in fields) for n in self.file.nodes)

    def _function_of(self, node: ast.AST) -> ast.AST | None:
        while node is not None and not isinstance(node, FUNCTIONS):
            node = self.file.parent.get(node)
        return node

    def _is_guarded(self, call: ast.Call, argument: ast.expr) -> bool:
        """Whether the function returned before the call, unless GUARD let a name through that the argument is, or is
        the beginning of. The guard is an `if` above the call in a block that holds it, so it ran if the call runs."""
        function, above, node = self._function_of(call), [], call
        while function is not None and node is not function:
            if isinstance(node, (ast.Lambda, *COMPREHENSIONS)):
                return False  # it may run later, and binds names of its own
            parent = self.file.parent[node]
            blocks = [value for _, value in ast.iter_fields(parent) if isinstance(value, list) and node in value]
            above += [s for block in blocks for s in block[: block.index(node)] if isinstance(s, ast.If)]
            node = parent
        scope = self.scope(function)
        for guard in above:
            either = isinstance(guard.test, ast.BoolOp) and isinstance(guard.test.op, ast.Or)
            for test in guard.test.values if either else [guard.test]:
                match test:
                    case ast.UnaryOp(op=ast.Not(), operand=ast.Call(func=func, args=[ast.Name(id=name)])):
                        asks = self.stands_for(func) == {GUARD} and isinstance(guard.body[-1], ast.Return)
                        if asks and self._is_settled(function, name, guard) and _begins(scope, argument, name):
                            return True
        return False

    @staticmethod
    def _is_settled(function: ast.AST, name: str, guard: ast.If) -> bool:
        """Nothing binds the name from the guard on, or in a scope that may run at any time."""
        stored = (n for n in ast.walk(function) if isinstance(n, ast.Name) and n.id == name and not _is_read(n))
        shared = (n for n in ast.walk(function) if isinstance(n, (ast.Global, ast.Nonlocal)) and name in n.names)
        return not any(n.lineno >= guard.lineno for n in stored) and not any(shared)

    def _is_listed_id(self, call: ast.Call, argument: ast.expr) -> bool:
        """Whether the argument is the id of an entry that a loop takes from the list of gate/timing.json, read there
        or by a method of the class that does nothing else."""
        function = self._function_of(call)
        match argument:
            case ast.Attribute(value=ast.Name(id=name), attr="id") if function is not None:
                given = self.scope(function).assigned.get(name, [])
            case _:
                return False
        match given:
            case [(ast.Attribute(value=ast.Call() as source, attr="py"), True)]:
                pass
            case _:
                return False
        owner, _, method = chain_of(source.func).partition(".")
        if owner == "self" and not source.args:
            # one def, and nothing in the file that puts another in its place
            replaced = (isinstance(n, ast.Attribute) and n.attr == method and not _is_read(n) for n in self.file.nodes)
            if any(replaced) or any(isinstance(n, ast.Constant) and n.value == method for n in self.file.nodes):
                return False
            cls = self.file.parent.get(function)
            defs = [s for s in getattr(cls, "body", []) if isinstance(s, ast.FunctionDef) and s.name == method]
            match defs:
                case [ast.FunctionDef(body=[ast.Return(value=ast.Call() as source)], decorator_list=[])]:
                    pass
                case _:
                    return False
        load, path = TIMING_LIST
        return load in self.stands_for(source.func) and [ast.unparse(a) for a in source.args] == [path]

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
            if _TEXT_DISCOVERS.search(self._text(node)):
                yield self.finding(node, "8", DISCOVERY)

    def programs(self, starters: Starters) -> Iterator[Finding]:
        """A child process given a test module to run. In one command, or handed to one of `starters`, which put it in
        a command: its dotted name or its file after `-m`, or its file after the interpreter. In a function that starts
        Python: the name or the file in any text, since the command may be made from it."""
        told: set[ast.AST] = set()
        for node, items, by_name in self._commands:
            if self._discovers(node, items):
                yield self.finding(node, "8", DISCOVERY)
            yield from self._given_to_run(items, by_name, told)
        for _, values in self._handed_on(starters):
            yield from self._given_to_run(values, True, told)
        for function in self._starting():
            for place, text in self._held(function, function):
                module = next((m for name in _NAMED.findall(text) if (m := self._run_module(name, True))), "")
                if module and place not in told and not self._imports_in(text):  # that is a program's, told already
                    told |= {place, *ast.walk(place)}
                    what = (
                        f"names the test module {module} where Python is started; what it reads there is not in sight"
                    )
                    yield self.finding(place, "8", f"{ast.unparse(place)[:80]} {what}")

    def _given_to_run(self, items: Iterable[ast.expr], by_name: bool, told: set[ast.AST]) -> Iterator[Finding]:
        for item in items:
            if module := next((m for text in self._texts(item) if (m := self._run_module(text, by_name))), ""):
                what = f"has a child process run the test module {module}; what it reads there is not in sight"
                told |= {item, *ast.walk(item), *(place for place, _ in self._held(item, self._function_of(item)))}
                yield self.finding(item, "8", f"{ast.unparse(item)[:80]} {what}")

    @functools.cached_property
    def _commands(self) -> list[tuple[ast.AST, list[ast.expr], bool]]:
        """(a display or a call that holds `-m` or the interpreter, its items, whether a module may be named in it)."""
        found = []
        for node in self.file.nodes:
            items = self._items(node)
            by_name = any((constant_text(item) or "").startswith("-m") for item in items)
            if by_name or any(map(self._is_interpreter, items)):
                found.append((node, items, by_name))
        return found

    @functools.cached_property
    def _calls(self) -> list[ast.Call]:
        return [node for node in self.file.nodes if isinstance(node, ast.Call)]

    def starters(self, known: Starters) -> Starters:
        """The functions of the file that put a parameter in a command that starts Python, or give it to one of
        `known` that does: by the dotted name, and a method by `.<name>` too, which any object may have."""
        given = [(node, [*items, *self._put_in(node)]) for node, items, _ in self._commands]
        found: Starters = defaultdict(set)
        for node, values in (*given, *self._handed_on(known)):
            function = self._function_of(node)
            if function is None:
                continue
            method = isinstance(self.file.parent[function], ast.ClassDef)
            static = any(chain_of(d) == "staticmethod" for d in function.decorator_list)
            a = function.args
            places = [p.arg for p in (*a.posonlyargs, *a.args)][1 if method and not static else 0 :]
            takes = {p: range(k, k + 1) for k, p in enumerate(places)} | {p.arg: range(0) for p in a.kwonlyargs}
            if a.vararg is not None:
                takes[a.vararg.arg] = range(len(places), sys.maxsize)
            names = {n.id for value in values for n in self._names_behind(value, function)}
            if ends := {(name, taken) for name, taken in takes.items() if name in names}:
                found[f"{self.file.module}.{self.file.qualname(function)}"] |= ends
                if method:
                    found[f".{function.name}"] |= ends
        return found

    def _called(self, func: ast.expr) -> set[str]:
        """The function a call names, as `starters` has it: a method of `self` by its class when that or a base of it
        defines one, and of any other object by its name alone."""
        if named := self.stands_for(func):
            return named
        if not isinstance(func, ast.Attribute):
            return {f"{self.file.module}.{chain_of(func)}"}
        cls = self.file.parent.get(func)
        while cls is not None and not isinstance(cls, ast.ClassDef):
            cls = self.file.parent.get(cls)
        if cls is not None and chain_of(func.value) in ("self", "cls"):
            for file, owner in self.tree.family(self.file, cls):
                if any(isinstance(s, FUNCTIONS) and s.name == func.attr for s in owner.body):
                    return {f"{file.module}.{file.qualname(owner)}.{func.attr}"}
        return {f".{func.attr}"}

    def _handed_on(self, starters: Starters) -> Iterator[tuple[ast.Call, list[ast.expr]]]:
        """(a call of one of `starters`, what it gives the parameters that end in a command); for a call one of them is
        given to, as `map(self.run, names)`, all it is given."""
        last = {name.rpartition(".")[2] for name in starters}

        def named(node: ast.expr) -> set[str]:
            name = node.attr if isinstance(node, ast.Attribute) else node.id if isinstance(node, ast.Name) else ""
            return self._called(node) & starters.keys() if name in last or name in self.file.names else set()

        for node in self._calls if starters else ():
            for name in sorted(named(node.func)):
                ends, gathers = starters[name], any(isinstance(p, ast.Starred) for p in node.args)
                values = [v for k, v in enumerate(node.args) if gathers or any(k in taken for _, taken in ends)]
                yield node, values + [k.value for k in node.keywords if k.arg in {None, *(name for name, _ in ends)}]
            if any(named(argument) for argument in node.args):
                yield node, [item for argument in node.args for item in self._items(argument) or [argument]]

    def _names_behind(self, node: ast.AST, function: ast.AST) -> list[ast.Name]:
        """The names an expression is made from, and those its local names are made from."""
        scope, stack, found = self.scope(function), [node], {}
        while stack:
            for n in ast.walk(stack.pop()):
                if isinstance(n, ast.Name) and n.id not in found:
                    found[n.id] = n
                    stack += [value for value, _ in scope.assigned.get(n.id, [])] + scope.holds.get(n.id, [])
        return list(found.values())

    def _starting(self) -> list[ast.AST]:
        """The outermost functions that name the interpreter, or a constant or an attribute the file gives it to."""
        marks = [n for n in self.file.nodes if self._is_python(n)]
        carried = set()
        for node in marks:
            if isinstance(node, ast.Constant):
                continue  # it may stand in a table of commands that are data
            while isinstance(node, ast.expr):
                node = self.file.parent[node]
            if isinstance(node, ast.Assign):
                kept = [t for t in node.targets if isinstance(t, ast.Attribute) or self._function_of(node) is None]
                carried |= {chain_of(t).rpartition(".")[2] for t in kept}
        for node in self.file.nodes if carried else ():
            name = node.id if isinstance(node, ast.Name) else node.attr if isinstance(node, ast.Attribute) else ""
            if name in carried:
                marks.append(node)
        found = {}
        for node in marks:
            while (node := self._function_of(node)) is not None:
                found[node], node = None, self.file.parent[node]
        return [f for f in found if self._function_of(self.file.parent[f]) is None]

    def _is_python(self, node: ast.AST) -> bool:
        match node:
            case ast.Constant(value=str() as text):
                return _PYTHON.match(text) is not None and not isinstance(self.file.parent[node], ast.Expr)
            case ast.Name() | ast.Attribute():
                return any(d == "sys.executable" or within(d, ("multiprocessing",)) for d in self.stands_for(node))
        return False

    def _held(self, node: ast.AST, function: ast.AST | None) -> Iterator[tuple[ast.AST, str]]:
        """(where it stands, each text in an expression or a function, and in the values its names and attributes
        have): a local name's, the module's or the class's, and those of another module's constant."""
        scope = self.scope(function) if function is not None else None
        stack, seen = [node], set()
        while stack:
            for n in ast.walk(stack.pop()):
                parent = self.file.parent.get(n)
                whole = not isinstance(parent, (ast.JoinedStr, ast.FormattedValue, ast.Expr)) and not self._is_sum(
                    parent
                )
                term = isinstance(n, ast.Constant) and self._is_sum(parent)  # of a sum that has computed terms too
                if term or (whole and (isinstance(n, (ast.Constant, ast.JoinedStr)) or self._is_sum(n))):
                    yield n, self._text(n)
                key = n.id if isinstance(n, ast.Name) else f".{n.attr}" if isinstance(n, ast.Attribute) else ""
                if key and _is_read(n) and key not in seen:
                    seen.add(key)
                    stack += self._values_of(n, scope)
                    for dotted in self.stands_for(n):
                        file, rest = self.tree.module_of(dotted)
                        values = file.values.get(rest[0], []) if file is not None and len(rest) == 1 else []
                        texts = (c for v in values if v is not None for c in ast.walk(v) if isinstance(c, ast.Constant))
                        yield from ((n, self._text(c)) for c in texts)

    def _values_of(self, node: ast.Name | ast.Attribute, scope: Scope | None = None) -> list[ast.expr]:
        """What the file gives a name, in the scope that reads it or at its top level, or an attribute of an object."""
        if isinstance(node, ast.Attribute):
            return self.kept.get(node.attr, [])
        if scope is not None and scope.binds(node.id):
            return [value for value, _ in scope.assigned.get(node.id, [])] + scope.holds.get(node.id, [])
        return [value for value in self.file.values.get(node.id, []) if value is not None]

    @staticmethod
    def _items(node: ast.AST) -> list[ast.expr]:
        """What a display or a call holds, what is spread in it in place."""
        match node:
            case ast.List(elts=parts) | ast.Tuple(elts=parts) | ast.Call(args=parts):
                spread = [p.value.elts if _is_spread_display(p) else [p] for p in parts]
                return [item for display in spread for item in display]
        return []

    def _discovers(self, node: ast.AST, items: list[ast.expr]) -> bool:
        """Whether a command runs unittest with no module named, or with `discover`: both run what they find."""
        texts = [constant_text(item) for item in items]
        runs = [k for k, t in enumerate(texts) if t == "-munittest" or (t == "unittest" and "-m" in texts[:k][-1:])]
        if not runs:
            return False
        texts = texts[runs[0] + 1 :] + [constant_text(item) for item in self._put_in(node)]
        named = [t for k, t in enumerate(texts) if t is None or not (t.startswith("-") or "-k" in texts[:k][-1:])]
        return not named or (named[0] or "").lower() == "discover"

    def _put_in(self, node: ast.AST) -> list[ast.expr]:
        """What is added to a command where it stands, or under the name it is given: the items, or the whole of what
        is joined to it."""
        parent = self.file.parent[node]
        if self._is_sum(parent) or isinstance(parent, ast.Starred):
            return [parent]
        function = self._function_of(node)
        if not isinstance(parent, ast.Assign) or function is None:
            return []
        names = {chain_of(target) for target in parent.targets}
        added = [v for name in sorted(names) for v in self.scope(function).holds.get(name, [])]
        for n in ast.walk(function):
            around = self.file.parent[n]
            if isinstance(n, ast.Name) and n.id in names and (self._is_sum(around) or isinstance(around, ast.Starred)):
                added.append(around)
        return added

    def _is_interpreter(self, node: ast.expr) -> bool:
        values = self.file.assigned.get(node.id, []) if isinstance(node, ast.Name) else []
        return any(
            "sys.executable" in self.stands_for(value)
            or re.fullmatch(r"(?:\S*/)?python[\d.]*", constant_text(value) or "") is not None
            for value in (node, *values)
        )

    def _texts(self, node: ast.expr) -> list[str]:
        """The texts an argument may be, or be made from, a computed part a HOLE."""
        texts = [f"{HOLE}/{end}" if (end := self._path_end(node)) else self._text(node)]
        if isinstance(node, (ast.Name, ast.Attribute, ast.Subscript, ast.Starred)):
            texts += [text for _, text in self._held(node, self._function_of(node))]
        return texts

    def _run_module(self, text: str, by_name: bool) -> str:
        """The test module, or the package of them, that a child process given the text runs, the first one a computed
        name may be; "" for none, and for a support module, which may hold a program of the tests' own."""
        named = text.lstrip(HOLE).lstrip("/")
        if by_name and not named.endswith(".py") and (text.startswith(f"{HOLE}.") or named.startswith("test_")):
            parts = named.split(".")  # below a package that is computed, or that the child's path holds
            if found := next((m for m in self.tree.test_modules if m.rpartition(".")[2] in parts[:2]), ""):
                return found
        head, hole, _ = named.partition(HOLE)
        found = within(head.rstrip(".") if hole else named, self.tree.tests | self.tree.packages) if by_name else ""
        if found in self.tree.packages and hole:
            return next((m for m in self.tree.test_modules if m.startswith(head)), "")
        if found == named in self.tree.packages or found.rpartition(".")[2].startswith("test_"):
            return found
        name = named.rpartition("/")[2]
        if not name.endswith(".py") or not name.startswith("test_"):
            return ""
        stem, hole, _ = name.removesuffix(".py").partition(HOLE)
        names = [(m, m.rpartition(".")[2]) for m in self.tree.test_modules]
        ends = [m for m, last in names if (last.startswith(stem) if hole else last == stem)]
        whole = named.removesuffix(".py").replace("/", ".")
        return next((m for m in ends if whole.endswith(m)), ends[0] if ends else "")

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
        if "import" not in text and "run_module" not in text and "-m " not in text:
            return set()
        text = _CONTINUED.sub(" ", text)
        named = [m.group(1) for pattern in (_TEXT_CALL, _TEXT_RUN) for m in pattern.finditer(text)]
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
