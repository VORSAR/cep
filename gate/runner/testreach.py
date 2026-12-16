"""The reach rule: test code reads a test or support module only by importing it under its full name, and loading a
test module only binds names.

The testreach row runs `findings` over the gate's Python, and the move proof (gate/bench/renamecheck.py) runs it on
both sides of a commit. With no finding two things hold, and the proof relies on both: every read of a test module's
name is in the source (`visible_reads` lists them), and loading a test module does nothing else.

Test code is every file in a `tests` directory and every proof driver; the rest of gate/ is product code, which only
clauses 1e and 3 judge. One clause each:

1. imports: none relative, none of `*` (1a), none that binds a package holding test code (1b), no test module reached
   through another module's name for it, and nothing imported that the rule cannot find (1c); a test package's
   `__init__.py` holds a docstring only (1d); product code imports no test code (1e);
2. a test module is never a value: its name stands only before a `.<name>` that is read;
3. nothing finds a module or a namespace at run time (`sys.modules`, `globals()`, an import whose name is computed);
4. a module and a class body only import, define and assign, and no name unittest or Python reads on a module is bound;
5. the values, decorators, defaults and base classes evaluated as the module loads have no effect;
6. a test does not read its own module's name or a docstring;
7. a function changes no value the module's tests share;
8. no string holds an import of a test or support module that exists: the text of a program a child process runs.

A name is resolved through the file's imports, then through the bindings of each module of gate/ it names. An import
anywhere in a file counts for all of it, so a shadowed name is refused, never missed. Whatever the rule cannot resolve
it refuses: `_Reach.uses` gives each occurrence of a test module as a Read or as a Finding, and as nothing else.

A listed site (tools/allowlists/testreach.json) waives one lookup of clause 3 in one function, and nothing more.
"""

import ast
import builtins
import dataclasses
import re
import sys
import warnings
from collections import defaultdict
from collections.abc import Collection, Iterable, Iterator, Mapping, Sequence

from gate.runner import allowlists

RULE = "testreach"
LIST = f"tools/allowlists/{RULE}.json"
INIT = "__init__.py"
DRIVERS = "gate/proofs/drivers/"


def _words(text: str) -> frozenset[str]:
    return frozenset(text.split())


# Read by unittest, or by Python itself (any `__x__`), on the module.
HARNESS = frozenset({"setUpModule", "tearDownModule", "load_tests"})
# Registered for the whole module from inside a test.
MODULE_CLEANUPS = frozenset({"addModuleCleanup", "doModuleCleanups", "enterModuleContext"})

# Modules that find modules, frames or objects by name, or run program text: every name of one is refused, so a name
# added to it later is too.
FINDERS = _words(
    "annotationlib bdb cProfile code codeop copyreg ctypes doctest frozen_importlib frozen_importlib_external gc "
    "imp importlib inspect logging.config modulefinder pdb pickle pkgutil profile pydoc runpy shelve test timeit "
    "trace zipimport"
)
FINDERS_ALLOWED = (
    "gc.collect",
    "importlib.abc",
    "importlib.machinery.ModuleSpec",
    "importlib.util.module_from_spec",
    "importlib.util.spec_from_loader",
)
# Modules with a lookup among ordinary names: refused as a value, and their private names refused.
HOLDERS = frozenset({"builtins", "operator", "sys", "unittest", "unittest.mock"})
HOLDERS_ALLOWED = frozenset({"sys.__stderr__", "sys.__stdin__", "sys.__stdout__"})
# The names above that a chain from an unknown value is followed at: `self.git.sys.modules`. The others are common
# attribute names (`run.code`, `self.trace`).
WALKED = frozenset({"builtins", "importlib", "inspect", "pickle", "pkgutil", "runpy", "sys"})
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
LOOKUP_ATTRIBUTES = _words(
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

MUTATORS = _words(
    "__delitem__ __iadd__ __ior__ __setitem__ add append appendleft clear difference_update discard extend "
    "extendleft insert intersection_update pop popitem popleft remove reverse rotate setdefault sort "
    "symmetric_difference_update update"
)
# The same of a stream, a queue and an event: of a value the module itself made by a call.
STREAMS = frozenset({"put", "seek", "set", "truncate", "write", "writelines"})
# Calls that set an attribute of their first argument, and calls that change it.
SETTERS = frozenset({"delattr", "object.__delattr__", "object.__setattr__", "setattr"})
CHANGERS = _words(
    "heapq.heapify heapq.heappop heapq.heappush heapq.heappushpop heapq.heapreplace next operator.delitem "
    "operator.iadd operator.ior operator.setitem random.shuffle"
)

ITEMWISE = frozenset({"enumerate", "iter", "list", "reversed", "sorted", "tuple", "zip"})  # give the items themselves
PARTS = frozenset({"get", "items", "values"})  # methods giving an object's parts, not copies of them

FUNCTIONS = (ast.FunctionDef, ast.AsyncFunctionDef)
DEFINITIONS = (*FUNCTIONS, ast.ClassDef)
COMPREHENSIONS = (ast.ListComp, ast.SetComp, ast.DictComp, ast.GeneratorExp)
MAIN_TEST = ast.dump(ast.parse('__name__ == "__main__"', mode="eval").body)
MAIN_BODIES = tuple(
    [ast.dump(s) for s in ast.parse(text).body] for text in ("unittest.main()", "import unittest\nunittest.main()")
)
TOP = "<module>"  # the qualname of module-level code in a site
HOLE = "\0"  # a computed part of a string

_PLACES = re.compile(r"%[sr]|\{\w*(?:![rsa])?\}")  # where `%` and `.format` put a value
_CONTINUED = re.compile(r"\\\n|#[^\n]*")  # a line continued, and a comment
_AS = r"(?:\s+as\s+\w+)?"
_TEXT_FROM = re.compile(rf"\bfrom\s+([\w.\0]+)\s+import\s+\(?\s*(\*|[\w\0]+{_AS}(?:\s*,\s*[\w\0]+{_AS})*)")
_TEXT_IMPORT = re.compile(rf"\bimport\s+([\w.\0]+{_AS}(?:\s*,\s*[\w.\0]+{_AS})*)")
_TEXT_CALL = re.compile(r"\b(?:import_module|__import__|run_module)\(\s*[\"']([\w.\0]+)")


@dataclasses.dataclass(frozen=True, order=True)
class Finding:
    path: str
    line: int
    clause: str
    text: str
    site: str = ""  # "<path>::<qualname> <lookup>" for clause 3, the one clause a listed site waives

    def __str__(self) -> str:
        return f"{self.path}:{self.line}: {self.text}"


@dataclasses.dataclass(frozen=True, order=True)
class Read:
    """One visible read of a test module's name: a from-import of it, or an attribute of a name an import binds."""

    module: str
    name: str
    path: str
    line: int


def in_scope(path: str) -> bool:
    """Whether the rule judges the file: the gate's Python, less the fixtures under testdata/."""
    return path.startswith("gate/") and path.endswith(".py") and "testdata" not in path.split("/")[:-1]


def is_test_code(path: str) -> bool:
    """A file under a `tests` directory, a proof driver, or one named as a test or support module anywhere else."""
    parts = path.split("/")
    named = parts[-1] == "support.py" or parts[-1].startswith(("test_", "support_"))
    named = named or "tests" in parts[:-1] or path.startswith(DRIVERS)
    return in_scope(path) and named


def module_name(path: str) -> str:
    return path.removesuffix(".py").removesuffix("/__init__").replace("/", ".")


def constant_head(node: ast.expr) -> tuple[str, bool]:
    """(the constant text `node` begins with, whether that is all of it): a string, a `+` or an f-string of them."""
    match node:
        case ast.Constant(value=str() as value):
            return value, True
        case ast.BinOp(left=left, op=ast.Add(), right=right):
            first, whole = constant_head(left)
            if not whole:
                return first, False
            second, whole = constant_head(right)
            return first + second, whole
        case ast.JoinedStr(values=values):
            text = ""
            for value in values:
                if isinstance(value, ast.FormattedValue):
                    if value.conversion != -1 or value.format_spec is not None:
                        return text, False
                    value = value.value
                part, whole = constant_head(value)
                text += part
                if not whole:
                    return text, False
            return text, True
    return "", False


def constant_text(node: ast.expr) -> str | None:
    """The value of a string constant, a `+` of them, or an f-string of them; None for anything computed."""
    text, whole = constant_head(node)
    return text if whole else None


def _within(dotted: str, names: Iterable[str]) -> str:
    """The longest of `names` that `dotted` is, or is inside of; "" when there is none."""
    return max((n for n in names if dotted == n or dotted.startswith(n + ".")), key=len, default="")


def _dunder(name: str) -> bool:
    return len(name) > 4 and name.startswith("__") and name.endswith("__")


def _argument(call: ast.Call, position: int, keyword: str) -> ast.expr | None:
    if len(call.args) > position and not any(isinstance(a, ast.Starred) for a in call.args[: position + 1]):
        return call.args[position]
    return next((k.value for k in call.keywords if k.arg == keyword), None)


def _evaluated_outside(node: ast.AST) -> list[ast.expr]:
    """The expressions of a def, class or lambda that the scope it stands in evaluates."""
    if isinstance(node, ast.ClassDef):
        return [*node.decorator_list, *node.bases, *(k.value for k in node.keywords)]
    defaults = [*node.args.defaults, *(d for d in node.args.kw_defaults if d is not None)]
    return defaults if isinstance(node, ast.Lambda) else [*node.decorator_list, *defaults]


def _bound(node: ast.AST) -> Iterator[tuple[str, ast.AST]]:
    """(name, the node that binds it) for every name the statement binds in its own scope, at any depth of `if`,
    `try` and `with`, never inside a nested scope but for a walrus in a comprehension."""
    stack = [node]
    while stack:
        n = stack.pop()
        if isinstance(n, (*DEFINITIONS, ast.Lambda)):
            if not isinstance(n, ast.Lambda):
                yield n.name, n
            stack += _evaluated_outside(n)
            continue
        if isinstance(n, COMPREHENSIONS):
            yield from ((w.target.id, w) for w in ast.walk(n) if isinstance(w, ast.NamedExpr))
            continue
        match n:
            case ast.Name(id=name, ctx=ast.Store()):
                yield name, n
            case ast.alias(name=name, asname=asname):
                yield asname or name.partition(".")[0], n
            case ast.ExceptHandler(name=str(name)) | ast.MatchAs(name=str(name)) | ast.MatchStar(name=str(name)):
                yield name, n
            case ast.MatchMapping(rest=str(name)):
                yield name, n
        stack += ast.iter_child_nodes(n)


def _chain(node: ast.expr) -> str:
    """`a.b.c` as text; "" for anything that is not a name and attributes of it."""
    match node:
        case ast.Name(id=name):
            return name
        case ast.Attribute(value=value, attr=attr):
            base = _chain(value)
            return base and f"{base}.{attr}"
    return ""


def _root(node: ast.expr) -> ast.Name | None:
    """The name an attribute or subscript chain starts from; a call's result starts from none."""
    while isinstance(node, (ast.Attribute, ast.Subscript)):
        node = node.value
    return node if isinstance(node, ast.Name) else None


def _filled(node: ast.AST) -> tuple[ast.expr, list[ast.expr]] | None:
    """(the pattern, the values put in it) of `"..." % values` and `"...".format(values)`; None for another node."""
    match node:
        case ast.BinOp(left=ast.Constant(value=str()) as left, op=ast.Mod(), right=right):
            return left, right.elts if isinstance(right, ast.Tuple) else [right]
        case ast.Call(func=ast.Attribute(value=ast.Constant(value=str()) as pattern, attr="format"), args=args):
            return pattern, args
    return None


class _File:
    """One module: its tree, what each name an import binds stands for, and what it binds at its top level."""

    def __init__(self, path: str, text: str) -> None:
        self.path, self.module = path, module_name(path)
        self.test, self.package = is_test_code(path), path.endswith("/" + INIT)
        with warnings.catch_warnings():
            warnings.simplefilter("ignore", SyntaxWarning)  # an escape warning says nothing about a read
            self.tree = ast.parse(text, filename=path)
        self.nodes = list(ast.walk(self.tree))
        self.parent = {child: node for node in self.nodes for child in ast.iter_child_nodes(node)}
        self.names: dict[str, set[str]] = defaultdict(set)  # a local name -> what the file's imports bind it to
        for node in self.nodes:
            if isinstance(node, (ast.Import, ast.ImportFrom)):
                for name, dotted, _ in self.imported(node):
                    self.names[name].add(dotted)
        self.assigned: dict[str, list[ast.expr]] = defaultdict(list)  # a name -> its values in any scope of the file
        for node in self.nodes:
            if isinstance(node, ast.Assign):
                for target in node.targets:
                    if isinstance(target, ast.Name):
                        self.assigned[target.id].append(node.value)
        self.defs = {s.name: s for s in self.tree.body if isinstance(s, DEFINITIONS)}
        self.values: dict[str, list[ast.expr | None]] = defaultdict(list)  # a top-level name -> each value assigned
        self.top = self._top()

    def imported(self, node: ast.Import | ast.ImportFrom) -> list[tuple[str, str, ast.alias]]:
        """(the name bound, the dotted name it stands for, the alias), one per name, `*` left out."""
        if isinstance(node, ast.Import):
            heads = [(a.asname or a.name.partition(".")[0], a) for a in node.names]
            return [(name, a.name if a.asname else name, a) for name, a in heads]
        source = self.source(node)
        return [(a.asname or a.name, f"{source}.{a.name}", a) for a in node.names if a.name != "*"]

    def source(self, node: ast.ImportFrom) -> str:
        """The module a from-import names, in full."""
        if not node.level:
            return node.module or ""
        package = self.module.split(".") if self.package else self.module.split(".")[:-1]
        base = package[: len(package) - node.level + 1]
        return ".".join([*base, *([node.module] if node.module else [])])

    def _top(self) -> dict[str, set[str]]:
        """A top-level name -> the dotted names it stands for, "" for a value of the module's own."""
        top: dict[str, set[str]] = defaultdict(set)
        for statement in self.tree.body:
            if isinstance(statement, ast.Delete):
                for target in statement.targets:
                    if isinstance(target, ast.Name):
                        top.pop(target.id, None)
                continue
            for name, node in _bound(statement):
                value = self._value(statement, name)
                self.values[name].append(value)
                alias = _chain(value) if value is not None else ""
                head, _, rest = alias.partition(".")
                if isinstance(node, ast.alias):
                    source = self.parent[node]
                    top[name] |= {dotted for bound, dotted, a in self.imported(source) if a is node and bound == name}
                elif head in self.names:
                    top[name] |= {f"{dotted}.{rest}" if rest else dotted for dotted in self.names[head]}
                else:
                    top[name].add("")
        return dict(top)

    @staticmethod
    def _value(statement: ast.stmt, name: str) -> ast.expr | None:
        """The value `name = <value>` assigns, or `name, other = <value>, 1`; None when the statement binds it in
        another form."""
        match statement:
            case ast.Assign(targets=targets, value=value):
                pairs = [(t, value) for t in targets]
            case ast.AnnAssign(target=target, value=ast.expr() as value):
                pairs = [(target, value)]
            case _:
                return None
        for target, value in pairs:
            if isinstance(target, ast.Name) and target.id == name:
                return value
            tuples = isinstance(target, ast.Tuple) and isinstance(value, ast.Tuple)
            parts = [*target.elts, *value.elts] if tuples and len(target.elts) == len(value.elts) else []
            if parts and not any(isinstance(e, ast.Starred) for e in parts):
                pairs += zip(target.elts, value.elts, strict=True)
        return None

    def qualname(self, node: ast.AST) -> str:
        names = []
        while node is not None:
            if isinstance(node, DEFINITIONS):
                names.append(node.name)
            node = self.parent.get(node)
        return ".".join(reversed(names)) or TOP

    def in_main_guard(self, node: ast.AST) -> bool:
        """Inside a top-level `if __name__ == "__main__":`. One that does more than run the tests is clause 4's."""
        while (parent := self.parent.get(node)) is not None and parent is not self.tree:
            node = parent
        return isinstance(node, ast.If) and ast.dump(node.test) == MAIN_TEST


def is_main_block(statement: ast.stmt) -> bool:
    """Exactly `if __name__ == "__main__": unittest.main()`, `import unittest` before it allowed."""
    if not isinstance(statement, ast.If) or statement.orelse or ast.dump(statement.test) != MAIN_TEST:
        return False
    return [ast.dump(s) for s in statement.body] in MAIN_BODIES


class _Tree:
    """Every file in scope, and what a dotted name stands for."""

    def __init__(self, texts: Mapping[str, str]) -> None:
        self.files = {f.module: f for f in (_File(p, texts[p]) for p in sorted(texts) if in_scope(p))}
        self.tests = {m for m, f in self.files.items() if f.test and not f.package}
        directories = {m.rpartition(".")[0] for m, f in self.files.items() if f.test and not f.package}
        self.packages = directories | {m for m, f in self.files.items() if f.test and f.package}  # of test code
        under = self.tests | self.packages
        self.holding = self.packages | {m.rsplit(".", k)[0] for m in under for k in range(1, m.count(".") + 1)}
        self.stems = {m.rpartition(".")[2] for m in self.tests}
        prefixes = {m.rsplit(".", k)[0] for m in self.files for k in range(1, m.count(".") + 1)}
        self.known = set(self.files) | prefixes

    def module_of(self, dotted: str) -> tuple[_File | None, list[str]]:
        """(the module `dotted` starts with, the names after it); (None, all its parts) outside gate/."""
        parts = dotted.split(".")
        for cut in range(len(parts), 0, -1):
            found = self.files.get(".".join(parts[:cut]))
            if found is not None:
                return found, parts[cut:]
        return None, parts

    def canonical(self, dotted: str, seen: frozenset[tuple[str, str]] = frozenset()) -> set[str]:
        """What a dotted name stands for, each module's own name for another followed: `git.sys.modules` is
        `sys.modules`. Outside gate/ the chain is cut at the last module of FINDERS or HOLDERS in it."""
        module, rest = self.module_of(dotted)
        if module is None:
            for k in range(len(rest) - 1, -1, -1):
                name = rest[k].lstrip("_")
                if name in (WALKED | {"gc", "operator"} if k else FINDERS | HOLDERS) and name != dotted:
                    return {".".join([name, *rest[k + 1 :]])}
            return {dotted}
        if not rest or (module.module, rest[0]) in seen:
            return {dotted}
        out: set[str] = set()
        for target in module.top.get(rest[0], {""}):
            if target:
                out |= self.canonical(".".join([target, *rest[1:]]), seen | {(module.module, rest[0])})
            else:
                out.add(dotted)
        return out

    def is_test_name(self, dotted: str) -> str:
        """The test module or test package `dotted` is, or names something in; "" when it is neither."""
        return _within(dotted, self.tests | self.packages)


class _Reach:
    """Clauses 1, 2, 3, 6 and 8 over one file. `uses` is the one resolver of reads: `findings` takes its Findings and
    `visible_reads` its Reads."""

    def __init__(self, tree: _Tree, file: _File) -> None:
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
            case ast.Attribute(value=value, attr=attr, ctx=ast.Load()) if value is node and not _dunder(attr):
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
                if _within(source, FINDERS | HOLDERS) or source in ("typing", "types", "threading"):
                    yield f"{source}.*"
            case ast.Import() | ast.ImportFrom() if self.file.test and self._in_class_body(node):
                for _, dotted, _ in self.file.imported(node):  # an attribute of the class holds the lookup
                    yield from (f for c in self.tree.canonical(dotted) for f in self._refused(None, None, c))
            case ast.Name(id=name, ctx=ast.Load()) if name in NAMESPACES or (
                _dunder(name) and name in LOOKUP_ATTRIBUTES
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
            if name is not None and isinstance(value, ast.Call) and _chain(value.func) == "vars" and value.args:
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
        if found := _within(dotted, LOOKUPS):
            if not (found == "unittest.main" and node is not None and self.file.in_main_guard(node)):
                yield found
            return
        if found := _within(dotted, FINDERS):
            if not _within(dotted, FINDERS_ALLOWED) and not self._named_only(node, parent, dotted):
                yield f"{dotted} as a value" if dotted == found else dotted
            return
        holder = _within(dotted, HOLDERS)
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
        argument = _argument(call, position, keyword)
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
                by_name = self._named_attribute(node) if _chain(node.func) == "getattr" else []
                if any(name == "id" and _chain(target) == "self" for target, name in by_name):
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
            found = _within(name, self.tree.tests)
            return {found} if found else set()
        in_tests = head.rpartition(".")[0] in self.tree.packages
        return set(sorted(m for m in self.tree.tests if in_tests and m.startswith(head))[:1])


class _Setup:
    """Clauses 4 and 7 over one test module: what it does as it loads, and what its functions change."""

    def __init__(self, reach: _Reach, changers: _Changers) -> None:
        self.reach, self.file, self.changers = reach, reach.file, changers
        self.kept = self._kept()

    def package(self) -> Iterator[Finding]:
        body = self.file.tree.body
        rest = body[1:] if body and isinstance(body[0], ast.Expr) and _is_text(body[0].value) else body
        for statement in rest[:1]:
            yield self.reach.finding(statement, "1d", "a test package's __init__.py holds only a docstring")

    def module_names(self) -> Iterator[Finding]:
        """Every binding of a name read on the module, in any form."""
        bound = [pair for statement in self.file.tree.body for pair in _bound(statement)]
        bound += [(name, n) for n in self.file.nodes if isinstance(n, ast.Global) for name in n.names]
        for name, node in bound:
            if name in HARNESS or _dunder(name):
                yield self._whole_module(node, name)
        for node in self.file.nodes:
            named = isinstance(node, ast.Attribute) and node.attr in MODULE_CLEANUPS
            if named or (isinstance(node, ast.Name) and node.id in MODULE_CLEANUPS):
                yield self._whole_module(node, node.attr if isinstance(node, ast.Attribute) else node.id)

    def _whole_module(self, node: ast.AST, name: str) -> Finding:
        return self.reach.finding(node, "4", f"{name} is set-up for the whole module; put it in the test's class")

    def statements(self, body: Sequence[ast.stmt], at_top: bool = True) -> Iterator[Finding]:
        for s in body:
            if isinstance(s, ast.ClassDef):
                yield from self.statements(s.body, at_top=False)
            elif not (_only_binds(s) or (at_top and is_main_block(s))):
                text = "this statement runs as the module loads; move it into a test or a class's setUp"
                yield self.reach.finding(s, "4", text)

    # Clause 7.

    def shared(self) -> Iterator[Finding]:
        for node in self.file.nodes:
            if isinstance(node, ast.Global):
                yield from (self._shared(node, name) for name in node.names)
                continue
            for changed in self._changed(node):
                if (owner := self._owner(changed)) is not None:
                    yield self._shared(node, owner)

    def _shared(self, node: ast.AST, name: str) -> Finding:
        text = f"{name} is shared by the module's tests; each test owns its world (testing.md rule 3)"
        return self.reach.finding(node, "7", text)

    def _changed(self, node: ast.AST) -> Iterator[ast.expr]:
        """The shared objects a node may change in place, itself or through a function it calls."""
        stream = isinstance(node, ast.Attribute) and node.attr in STREAMS
        for value, setter in self.changers.changed(self.reach, node):
            for one in _alternatives(value):
                root = _root(one)
                made = self.file.values.get(root.id, ()) if root is not None else ()
                if stream and not any(isinstance(value, ast.Call) for value in made):
                    continue
                if setter or self._holds_values(one):
                    yield one

    def _holds_values(self, node: ast.expr) -> bool:
        """A value of test code, or the process's environment: a product module's own state is not this clause's."""
        root = _root(node)
        if root is None:
            return self._result(node) is not None
        if root.id not in self.file.names:
            return not (isinstance(node, ast.Name) and node.id in self.file.defs)
        for dotted in self.reach.stands_for(node):
            module = _within(dotted, self.reach.tree.tests)
            if (module and dotted != module) or _within(dotted, ("os.environ",)):
                return True
        return False

    def _owner(self, node: ast.expr) -> str | None:
        """The shared name an object is reached from, when the code is in a function and no scope of it binds the
        name; None for an object of the function's own."""
        root = _root(node)
        if root is None:
            return self._result(node)
        scope, inside, own = self.file.parent.get(root), False, False
        while scope is not None:
            if isinstance(scope, COMPREHENSIONS):
                names = {n.id for g in scope.generators for n in ast.walk(g.target) if isinstance(n, ast.Name)}
                own = own or root.id in names
            if isinstance(scope, (*FUNCTIONS, ast.Lambda)):
                inside = True
                if own or root.id in self._locals(scope):
                    return self._alias(scope, node, root)
            scope = self.file.parent.get(scope)
        if not inside or not (root.id in self.file.top or root.id in self.file.names):
            return None
        if root.id in self.reach.modules and isinstance(node, ast.Name):
            return None  # a store on the module itself is clause 2's
        return root.id if root.id not in self.reach.modules else ".".join(_chain(node).split(".")[:2]) or root.id

    def _result(self, node: ast.expr) -> str | None:
        """The shared value the function called gives out: its module's own, or one value for every call."""
        while isinstance(node, (ast.Attribute, ast.Subscript)):
            node = node.value
        if not isinstance(node, ast.Call):
            return None
        return next(
            (name for called in self.changers.called(self.reach, node.func) if (name := _given_out(*called))), None
        )

    def _alias(self, scope: ast.AST, node: ast.expr, root: ast.Name) -> str | None:
        """The shared value a local name, or an attribute of `self` or `cls`, was given: changed through either, it is
        changed for every test."""
        if root.id in ("self", "cls"):
            parts = _chain(node).split(".")
            return self.kept.get(parts[1]) if len(parts) > 1 else None
        if (scope, root.id) in self.seen:
            return None
        self.seen.add((scope, root.id))
        for value in self._given_values(scope, root.id):
            for one in _alternatives(value):
                if isinstance(one, ast.Call) and isinstance(one.func, ast.Attribute) and one.func.attr in PARTS:
                    one = one.func.value
                if self._holds_values(one) and (owner := self._owner(one)) is not None:
                    self.seen.discard((scope, root.id))
                    return owner
        self.seen.discard((scope, root.id))
        return None

    def _given_values(self, scope: ast.AST, name: str) -> Iterator[ast.expr]:
        """What a function gives one of its names: a default, and each value assigned; for an item of a loop over
        `zip(a, b)` and its like, the collections themselves."""
        a = scope.args
        positional = [p.arg for p in (*a.posonlyargs, *a.args)]
        defaults = zip(reversed(positional), reversed(a.defaults), strict=False)
        yield from (value for parameter, value in defaults if parameter == name)
        keywords = zip(a.kwonlyargs, a.kw_defaults, strict=True)
        yield from (value for parameter, value in keywords if parameter.arg == name and value is not None)
        for value, iterated in _Scope(self.file, scope).assigned.get(name, []) if isinstance(scope, FUNCTIONS) else []:
            if iterated and isinstance(value, ast.Call) and _chain(value.func) in ITEMWISE:
                yield from value.args
            else:
                yield value

    def _kept(self) -> dict[str, str]:
        """An attribute of a class or its instances -> the shared value it was given: `self.rows = ROWS`."""
        self.seen: set[tuple[ast.AST, str]] = set()
        self.kept = {}
        kept = {}
        for node in self.file.nodes:
            if isinstance(node, ast.Assign) and _root(node.value) is not None and self._holds_values(node.value):
                for target in node.targets:
                    chain = _chain(target).split(".")
                    if len(chain) == 2 and chain[0] in ("self", "cls") and (owner := self._owner(node.value)):
                        kept[chain[1]] = owner
                    if len(chain) == 1 and isinstance(self.file.parent[node], ast.ClassDef):
                        kept[chain[0]] = _root(node.value).id
        return kept

    def _locals(self, function: ast.AST) -> set[str]:
        """The names a function binds, an import apart: it binds what every module shares."""
        names = {a.arg for a in ast.walk(function.args) if isinstance(a, ast.arg)}
        for s in function.body if isinstance(function, FUNCTIONS) else [function.body]:
            names |= {name for name, node in _bound(s) if not isinstance(node, ast.alias)}
        return names


class _Changers:
    """Which parameters each function of gate/ changes in place, itself or through another it hands them to."""

    def __init__(self, reaches: Mapping[str, _Reach]) -> None:
        self.reaches = reaches
        self.known: dict[ast.AST, set[str]] = {}
        self.methods: dict[str, list[tuple[_Reach, ast.AST]]] = defaultdict(list)  # those of test code, by name
        for reach in reaches.values():
            for node in reach.file.nodes if reach.file.test else ():
                if isinstance(node, FUNCTIONS) and isinstance(reach.file.parent.get(node), ast.ClassDef):
                    self.methods[node.name].append((reach, node))
        self.local: dict[tuple[str, str], list[ast.AST]] = defaultdict(list)  # (module, name) -> defs in functions
        for module, reach in reaches.items():
            for node in reach.file.nodes if reach.file.test else ():
                if isinstance(node, FUNCTIONS) and not isinstance(
                    reach.file.parent.get(node), (ast.ClassDef, ast.Module)
                ):
                    self.local[module, node.name].append(node)
                if isinstance(node, ast.Assign) and isinstance(node.value, ast.Lambda):
                    for target in node.targets:
                        self.local[module, _chain(target)].append(node.value)

    def changed(self, reach: _Reach, node: ast.AST) -> Iterator[tuple[ast.expr, bool]]:
        """(each object a node changes in place, whether it sets an attribute or an item of it)."""
        match node:
            case ast.Attribute(value=value, ctx=ast.Store() | ast.Del()):
                yield value, True
            case ast.Subscript(value=value, ctx=ast.Store() | ast.Del()):
                yield value, True
            case ast.Attribute(value=value, attr=attr) if attr in MUTATORS | STREAMS:
                yield value, False  # called here, or handed to what calls it: `addCleanup(SEEN.clear)`
            case ast.AugAssign(target=ast.Name() as target) if not _is_constant(reach.file, target):
                yield target, False
            case ast.Call(func=func, args=[first, *_]):
                names = reach.stands_for(func) or {_chain(func)}
                if names & (SETTERS | CHANGERS):
                    yield first, bool(names & SETTERS)
        if isinstance(node, ast.Call):
            for callee, function, first in self.called(reach, node.func):
                changed = self.parameters(callee, function)
                yield from ((value, False) for name, value in _given(node, function, first) if name in changed)

    def called(self, reach: _Reach, func: ast.expr) -> Iterator[tuple[_Reach, ast.AST, int]]:
        """(where it is, a function the call may run, the position of its first argument)."""
        if isinstance(func, ast.Attribute) and _chain(func.value) in ("self", "cls"):
            for callee, method in self.methods.get(func.attr, []):
                static = any(_chain(d) == "staticmethod" for d in method.decorator_list)
                yield callee, method, 0 if static else 1
            return
        imported = reach.stands_for(func)
        if not imported:
            yield from ((reach, function, 0) for function in self.local.get((reach.file.module, _chain(func)), []))
        for dotted in imported or {f"{reach.file.module}.{_chain(func)}"}:
            file, rest = reach.tree.module_of(dotted)
            function = file.defs.get(rest[0]) if file is not None and len(rest) == 1 else None
            if isinstance(function, FUNCTIONS):
                yield self.reaches[file.module], function, 0

    def parameters(self, reach: _Reach, function: ast.AST) -> set[str]:
        """The names of the parameters a function changes."""
        if function in self.known:
            return self.known[function]
        self.known[function] = set()  # a recursive call adds nothing of its own
        named = {a.arg for a in ast.walk(function.args) if isinstance(a, ast.arg)}
        changed: set[str] = set()
        for node in ast.walk(function):
            for value, _ in self.changed(reach, node):
                changed |= {root.id for one in _alternatives(value) if (root := _root(one)) is not None} & named
        self.known[function] = changed
        return changed


def _given(call: ast.Call, function: ast.AST, first: int) -> Iterator[tuple[str, ast.expr]]:
    """(the parameter, the value a call gives it), the call's first value going to the parameter at `first`."""
    a = function.args
    positional = [p.arg for p in (*a.posonlyargs, *a.args)][first:]
    for k, value in enumerate(call.args):
        if k < len(positional):
            yield positional[k], value
        elif a.vararg is not None:
            yield a.vararg.arg, value
    named = {p.arg for p in (*a.posonlyargs, *a.args, *a.kwonlyargs)}
    for keyword in call.keywords:
        if keyword.arg in named:
            yield keyword.arg, keyword.value
        elif a.kwarg is not None:
            yield a.kwarg.arg, keyword.value


def _is_constant(file: _File, node: ast.expr) -> bool:
    """A name `+=` gives a new value, since every value it is given, in any scope of the file, is one that does not
    change: a number, text, a tuple, a comparison, or one made of these."""
    stack, seen = [node], set()
    while stack:
        match stack.pop():
            case ast.Name(id=name):
                stack += file.assigned.get(name, []) if name not in seen else []
                seen.add(name)
            case ast.BinOp(left=left, right=right):
                stack += [left, right]
            case ast.Constant() | ast.JoinedStr() | ast.Tuple() | ast.Compare():
                pass
            case _:
                return False
    return True


def _given_out(reach: _Reach, function: ast.AST, _: int) -> str | None:
    """The module's value a function returns itself; its own name when it is cached, so every call gets one value."""
    if isinstance(function, ast.Lambda):
        return None
    cached = any(_chain(d.func if isinstance(d, ast.Call) else d).endswith("cache") for d in function.decorator_list)
    if cached:
        return f"{function.name}()"
    scope = _Scope(reach.file, function)
    for node in ast.walk(function):
        if isinstance(node, ast.Return) and node.value is not None:
            for one in _alternatives(node.value):
                root = _root(one)
                if root is not None and root.id in reach.file.values and not scope.binds(root.id):
                    return root.id
    return None


def _alternatives(node: ast.expr) -> Iterator[ast.expr]:
    """The expressions whose value an expression may be: `a or b`, `a if x else b`, `(n := a)`."""
    match node:
        case ast.BoolOp(values=values):
            yield from (one for value in values for one in _alternatives(value))
        case ast.IfExp(body=body, orelse=orelse):
            yield from (*_alternatives(body), *_alternatives(orelse))
        case ast.NamedExpr(value=value):
            yield from _alternatives(value)
        case _:
            yield node


def _is_text(node: ast.expr) -> bool:
    return isinstance(node, ast.Constant) and isinstance(node.value, str)


def _only_binds(s: ast.stmt) -> bool:
    """Whether a statement at module or class level does nothing but bind names, its values apart (clause 5's)."""
    match s:
        case (
            ast.Import() | ast.ImportFrom() | ast.FunctionDef() | ast.AsyncFunctionDef() | ast.Pass() | ast.TypeAlias()
        ):
            return True
        case ast.Expr(value=ast.Constant()):
            return True
        case ast.Delete(targets=targets):
            return all(isinstance(t, ast.Name) for t in targets)
        case ast.Assign(targets=targets):
            return all(_is_name(t) for t in targets)
        case ast.AnnAssign(target=target) | ast.AugAssign(target=target):
            return isinstance(target, ast.Name)
    return False


def _is_name(target: ast.expr) -> bool:
    if isinstance(target, (ast.Tuple, ast.List)):
        return all(_is_name(t) for t in target.elts)
    return isinstance(target, ast.Name) or (isinstance(target, ast.Starred) and _is_name(target.value))


# Clause 5's lists. A call is effect-free when it makes a value of these, is a method below of a value made so, or is
# a repository function or class whose own body does no more.
BUILTINS = _words(
    "abs all any ascii bin bool bytearray bytes chr classmethod complex dict dir divmod enumerate filter float "
    "format frozenset getattr hasattr hash hex int isinstance issubclass iter len list map max min next object "
    "oct ord pow property range repr reversed round set slice sorted staticmethod str sum super tuple type vars "
    "zip"
) | {n for n, v in vars(builtins).items() if isinstance(v, type) and issubclass(v, BaseException)}
# Standard modules whose every function only makes a value, and single functions and classes of others.
PURE_MODULES = frozenset({"collections", "dataclasses", "datetime", "itertools", "math", "os.path", "re", "textwrap"})
PURE = _words(
    "ast.literal_eval ast.parse calendar.timegm contextlib.contextmanager copy.copy copy.deepcopy functools.cache "
    "functools.lru_cache functools.partial hashlib.sha256 io.BytesIO io.StringIO json.dumps json.loads "
    "os.environ.get pathlib.Path tomllib.load tomllib.loads types.SimpleNamespace unicodedata.category "
    "unicodedata.normalize unittest.expectedFailure unittest.mock.patch unittest.mock.patch.dict "
    "unittest.mock.patch.multiple unittest.mock.patch.object unittest.skip unittest.skipIf unittest.skipUnless "
    "zlib.compress"
)
# Callables that keep the function they are given and do not call it.
KEEPS = frozenset(
    {"classmethod", "functools.cache", "functools.lru_cache", "functools.partial", "property", "staticmethod"}
)
# Methods with no effect on any standard value that has them. `replace` renames a file when it has one argument (a
# Path's), so it needs two, or a value known to be text.
METHODS = _words(
    "absolute as_posix astimezone bit_count casefold center combine copy count date decode difference digest "
    "encode endswith exists expandtabs expanduser find findall finditer format format_map from_bytes fromhex "
    "fromisoformat fromkeys fromtimestamp fullmatch get getvalue glob group groupdict groups hex hexdigest index "
    "intersection is_absolute is_dir is_file isalnum isalpha isascii isdecimal isdigit isdisjoint isidentifier "
    "islower isnumeric isoformat isprintable isspace issubset issuperset istitle isupper items iterdir join "
    "joinpath keys ljust lower lstrip maketrans match most_common now parse partition read_bytes read_text "
    "relative_to removeprefix removesuffix resolve rfind rglob rindex rjust rpartition rsplit rstrip search span "
    "split splitlines startswith strftime strip strptime sub swapcase symmetric_difference time timestamp "
    "timetuple title to_bytes today total_seconds translate union upper utctimetuple values weekday with_name "
    "with_stem with_suffix zfill"
)
# Methods that change their object: allowed on a value the same function made.
ON_OWN = MUTATORS | frozenset({"close", "read", "readline", "readlines", "seek", "write", "writelines", "writestr"})
OPENS = frozenset({"r", "rb", "rt", "tr", "br"})
ARCHIVE = "zipfile.ZipFile"
MAKERS = frozenset({"copy.deepcopy", "io.BytesIO", "io.StringIO", "json.loads", "tomllib.load", "tomllib.loads"})
# Standard base classes whose instances are made without an effect.
BASES = _words(
    "abc.ABC argparse ast.NodeTransformer ast.NodeVisitor collections contextlib.AbstractContextManager enum "
    "html.parser.HTMLParser importlib.abc json.JSONDecoder json.JSONEncoder string.Formatter typing unittest"
)
EXPLICIT = frozenset({"__call__", "__enter__", "__exit__", "__aenter__", "__aexit__"})  # run only where they are named
CLASS_HOOKS = frozenset({"__init_subclass__", "__set_name__"})
DEEP, OWN, NOT_OWN = 2, 1, 0  # made here to any depth; made here, holding other objects; made elsewhere


def _pure(name: str) -> bool:
    """A standard callable with no effect: listed, of a listed module, or a method above of a class of either."""
    if name in PURE:
        return True
    module = _within(name, PURE_MODULES)
    rest = name[len(module) + 1 :] if module else name[len(_within(name, PURE)) + 1 :]
    return bool(module and rest and "." not in rest) or (
        bool(module or _within(name, PURE)) and name.rpartition(".")[2] in METHODS
    )


# Where a standard callable takes a function it calls: the position by its name, and the keywords of any.
CALLED_AT = {
    "collections.defaultdict": 0,
    "filter": 0,
    "itertools.accumulate": 1,
    "itertools.dropwhile": 0,
    "itertools.filterfalse": 0,
    "itertools.groupby": 1,
    "itertools.starmap": 0,
    "itertools.takewhile": 0,
    "iter": 0,
    "map": 0,
    "re.sub": 1,
    "re.subn": 1,
    "sub": 0,
}
CALLED_AS = _words(
    "cls default default_factory func key object_hook object_pairs_hook parse_constant parse_float parse_int repl"
)


class _Scope:
    """Where an expression is evaluated: at the top of a module (`function` None), or in a function being followed."""

    def __init__(self, file: _File, function: ast.AST | None = None) -> None:
        self.file, self.function = file, function
        self.parameters: set[str] = set()
        self.nested: set[str] = set()
        self.assigned: dict[str, list[tuple[ast.expr, bool]]] = defaultdict(list)  # name -> (value, iterated over)
        self.unknown: set[str] = set()  # names bound in a form whose value is not followed
        self.holds: dict[str, list[ast.expr]] = defaultdict(list)  # name -> what is put in its value
        if function is None:
            return
        self.parameters = {a.arg for a in ast.walk(function.args) if isinstance(a, ast.arg)}
        for node in (n for s in function.body for n in ast.walk(s)):
            self._bind(node)

    def _bind(self, node: ast.AST) -> None:
        match node:
            case ast.Call(func=ast.Attribute(value=value, attr=attr)) if attr in MUTATORS:
                if (root := _root(value)) is not None:
                    self.holds[root.id] += [*node.args, *(k.value for k in node.keywords)]
            case ast.AugAssign(target=target, value=value):
                if (root := _root(target)) is not None:
                    self.holds[root.id].append(value)
            case ast.Assign(targets=targets, value=value):
                for target in targets:
                    self._assign(target, value, False)
            case ast.AnnAssign(target=target, value=ast.expr() as value) | ast.NamedExpr(target=target, value=value):
                self._assign(target, value, False)
            case ast.For(target=target, iter=value) | ast.AsyncFor(target=target, iter=value):
                self._assign(target, value, True)
            case ast.comprehension(target=target, iter=value):
                self._assign(target, value, True)
            case ast.withitem(context_expr=value, optional_vars=ast.expr() as target):
                self._assign(target, value, False)
            case ast.FunctionDef(name=name) | ast.AsyncFunctionDef(name=name) | ast.ClassDef(name=name):
                self.nested.add(name)
                if not isinstance(node, ast.ClassDef):
                    self.parameters |= {a.arg for a in ast.walk(node.args) if isinstance(a, ast.arg)}
            case ast.Lambda(args=args):
                self.parameters |= {a.arg for a in ast.walk(args) if isinstance(a, ast.arg)}
            case ast.ExceptHandler(name=str(name)) | ast.MatchAs(name=str(name)) | ast.MatchStar(name=str(name)):
                self.unknown.add(name)
            case ast.MatchMapping(rest=str(name)):
                self.unknown.add(name)

    def _assign(self, target: ast.expr, value: ast.expr, iterated: bool) -> None:
        """A tuple's parts are parts of the value, as an iteration's item is."""
        if isinstance(target, ast.Name):
            self.assigned[target.id].append((value, iterated))
        elif (root := _root(target)) is not None:
            self.holds[root.id].append(value)
        elif isinstance(target, (ast.Tuple, ast.List)):
            for part in target.elts:
                self._assign(part.value if isinstance(part, ast.Starred) else part, value, True)

    def same(self, name: str) -> set[str]:
        """The names that may stand for the same object: `t = s` makes `s` and `t` one."""
        pairs = [(n, v.id) for n, given in self.assigned.items() for v, _ in given if isinstance(v, ast.Name)]
        found = {name}
        while more := {b for a, b in pairs if a in found} | {a for a, b in pairs if b in found}:
            if more <= found:
                break
            found |= more
        return found

    def binds(self, name: str) -> bool:
        return name in self.parameters or name in self.assigned or name in self.nested or name in self.unknown


class _Effects:
    """Clause 5: whether evaluating an expression as a module loads does anything but make a value. It follows the
    repository's functions and classes from their source; whatever it does not know is an effect."""

    def __init__(self, tree: _Tree, reaches: Mapping[str, _Reach]) -> None:
        self.tree, self.reaches = tree, reaches
        self.done: dict[tuple[str, int], str] = {}
        self.methods: dict[str, list[tuple[_File, ast.AST]]] = defaultdict(list)  # a name -> each class's method
        self.properties: dict[str, list[tuple[_File, ast.AST]]] = defaultdict(list)
        for file in tree.files.values():
            for node in file.nodes:
                if isinstance(node, FUNCTIONS) and isinstance(file.parent.get(node), ast.ClassDef):
                    self.methods[node.name].append((file, node))
                    if any(
                        _chain(d).rpartition(".")[2] in ("property", "cached_property") for d in node.decorator_list
                    ):
                        self.properties[node.name].append((file, node))

    def module(self, file: _File) -> Iterator[Finding]:
        yield from self._body(file, file.tree.body)

    def _body(self, file: _File, body: Sequence[ast.stmt]) -> Iterator[Finding]:
        scope = _Scope(file)
        for s in body:
            match s:
                case ast.Assign(targets=[target, *_], value=value):
                    yield from self._judged(scope, s, ast.unparse(target), [value])
                case ast.AnnAssign(target=target, annotation=annotation, value=value):
                    values = [annotation] if value is None else [annotation, value]
                    yield from self._judged(scope, s, ast.unparse(target), values)
                case ast.AugAssign(target=target, value=value):
                    yield from self._judged(scope, s, ast.unparse(target), [value])
                    if self.own(scope, target) == NOT_OWN:
                        yield self._finding(scope, s, ast.unparse(target), "changes a value made elsewhere")
                case ast.FunctionDef() | ast.AsyncFunctionDef():
                    yield from self._definition(scope, s)
                case ast.ClassDef():
                    yield from self._definition(scope, s)
                    yield from self._body(file, s.body)

    def _definition(self, scope: _Scope, node: ast.AST) -> Iterator[Finding]:
        plain = [e for e in _evaluated_outside(node) if e not in node.decorator_list]
        if isinstance(node, FUNCTIONS):  # evaluated by the floor Python, which runs the gate's entry points
            plain += [a.annotation for a in ast.walk(node.args) if isinstance(a, ast.arg) and a.annotation is not None]
            plain += [node.returns] if node.returns is not None else []
        yield from self._judged(scope, node, node.name, plain)
        for decorator in node.decorator_list:
            why = self.decorator(scope, decorator)
            if why:
                yield self._finding(scope, decorator, node.name, why)
        if isinstance(node, ast.ClassDef) and (why := self.subclassing(scope, node)):
            yield self._finding(scope, node, node.name, why)
        if node.name in CLASS_HOOKS:
            yield self._finding(scope, node, node.name, "runs as a class that uses it is made")

    def _judged(self, scope: _Scope, node: ast.AST, name: str, values: Iterable[ast.expr]) -> Iterator[Finding]:
        for value in values:
            if why := self.effect(scope, value):
                yield self._finding(scope, node, name, why)

    def _finding(self, scope: _Scope, node: ast.AST, name: str, why: str) -> Finding:
        text = f"{name}'s value has an effect as the module loads: {why}"
        return Finding(scope.file.path, node.lineno, "5", text)

    def decorator(self, scope: _Scope, node: ast.expr) -> str:
        """A bare `@reg` is the call `reg(f)`, and `@reg(x)` the call `reg(x)`; a property's `@x.setter` is neither."""
        if isinstance(node, ast.Call):
            return self.effect(scope, node)
        if isinstance(node, ast.Attribute) and node.attr in ("setter", "deleter", "getter"):
            return ""
        return self.call(scope, ast.Call(func=node, args=[], keywords=[]))

    def subclassing(self, scope: _Scope, node: ast.ClassDef) -> str:
        """Why making the class runs code: a metaclass, or a hook of a base class of the repository."""
        if any(k.arg == "metaclass" or k.arg is None for k in node.keywords):
            return "a metaclass"
        for file, base in self.bases(scope.file, node):
            if base is None:
                return "a base class the check cannot read"
            if any(isinstance(s, FUNCTIONS) and s.name == "__init_subclass__" for s in base.body):
                return f"__init_subclass__ of {file.module}.{base.name}"
            if why := self.subclassing(_Scope(file), base):
                return why
        return ""

    def bases(self, file: _File, node: ast.ClassDef) -> Iterator[tuple[_File, ast.ClassDef | None]]:
        """Each repository base class; None for one that resolves to nothing. A standard one is left out."""
        for base in node.bases:
            base = base.value if isinstance(base, ast.Subscript) else base
            dotted = self.named(_Scope(file), base)
            if not dotted:
                if not (isinstance(base, ast.Name) and base.id in BUILTINS) and not isinstance(base, ast.Call):
                    yield file, None
                continue
            for name in sorted(dotted):
                found = self.definition(name)
                if found is not None and isinstance(found[1], ast.ClassDef):
                    yield found[0], found[1]
                elif name.partition(".")[0] == "gate":
                    yield file, None

    def named(self, scope: _Scope, node: ast.expr) -> set[str]:
        """The canonical names an expression stands for in a scope: the file's imports and its own definitions."""
        root = _root(node)
        if root is None or scope.binds(root.id):
            return set()
        if root.id in scope.file.names:
            return self.reaches[scope.file.module].stands_for(node)
        chain = _chain(node)
        if root.id in scope.file.top and chain:
            return self.tree.canonical(f"{scope.file.module}.{chain}")
        return set()

    def definition(self, dotted: str) -> tuple[_File, ast.AST] | None:
        """The function, class or method of the repository a canonical name is."""
        file, rest = self.tree.module_of(dotted)
        if file is None or not rest or len(file.values.get(rest[0], [])) != 1:
            return None  # bound twice, it may be either
        node = file.defs.get(rest[0])
        for name in rest[1:]:
            members = node.body if isinstance(node, ast.ClassDef) else []
            named = [s for s in members if isinstance(s, DEFINITIONS) and s.name == name]
            node = named[0] if len(named) == 1 else None
        return (file, node) if node is not None else None

    def effect(self, scope: _Scope, node: ast.AST) -> str:
        """Why evaluating `node` has an effect; "" when it has none. A lambda's body runs only when it is called."""
        stack: list[ast.AST] = [node]
        while stack:
            n = stack.pop()
            if isinstance(n, ast.Lambda) and scope.function is None:
                stack += _evaluated_outside(n)
                continue
            if isinstance(n, ast.Call) and (why := self.call(scope, n)):
                return why
            if isinstance(n, ast.Attribute) and isinstance(n.ctx, ast.Load) and (why := self._property(scope, n)):
                return why
            stack += ast.iter_child_nodes(n)
        return ""

    def _property(self, scope: _Scope, node: ast.Attribute) -> str:
        """A property of that name in any class of the repository may be the one read, unless the base is a module."""
        bases = self.named(scope, node.value)
        if node.attr not in self.properties or (bases and all(self._has_no_properties(b) for b in bases)):
            return ""
        return next((why for f, m in self.properties[node.attr] if (why := self.follow(f, m))), "")

    def _has_no_properties(self, dotted: str) -> bool:
        """A module, a class itself or a standard object: none runs a repository property."""
        file, rest = self.tree.module_of(dotted)
        return file is None or not rest or self.definition(dotted) is not None

    def call(self, scope: _Scope, call: ast.Call) -> str:
        func = call.func
        dotted = self.named(scope, func)
        if dotted:
            return next((why for name in sorted(dotted) if (why := self._named_call(scope, call, name))), "")
        if isinstance(func, ast.Name):
            if func.id in scope.nested:
                return ""  # its body is judged with the function's
            if scope.binds(func.id):
                return f"calls {func.id}, which it was given"
            if func.id == "open":
                mode = _argument(call, 1, "mode")
                reads = mode is None or (isinstance(mode, ast.Constant) and mode.value in OPENS)
                reads = reads and not any(k.arg in (None, "opener") for k in call.keywords)
                return "" if reads else "open for writing"
            if func.id not in BUILTINS or (func.id == "type" and len(call.args) != 1):
                return func.id
            if func.id == "next" and call.args and self.own(scope, call.args[0]) == NOT_OWN:
                return f"next({ast.unparse(call.args[0])[:40]}) changes a value made elsewhere"
            return "" if func.id in KEEPS else self._given(scope, call, func.id)
        if isinstance(func, ast.Attribute):
            return self._method(scope, call, func)
        return f"calls {ast.unparse(func)[:40]}"

    def _named_call(self, scope: _Scope, call: ast.Call, name: str) -> str:
        found = self.definition(name)
        if found is not None:
            return self.follow(*found)
        if name == ARCHIVE and self._in_memory(scope, call):
            return ""
        if _pure(name):
            return "" if name in KEEPS else self._given(scope, call, name)
        file, rest = self.tree.module_of(name)
        if isinstance(call.func, ast.Attribute) and file is not None and len(rest) > 1:
            return self._method(scope, call, call.func)  # a method of a module's constant
        return name

    def _given(self, scope: _Scope, call: ast.Call, name: str) -> str:
        """A function given to a standard callable may be called by it: one in a place the callable calls is judged as
        that call, and one anywhere else is followed when it is the repository's."""
        called = [k.value for k in call.keywords if k.arg in CALLED_AS]
        if name in CALLED_AT and (argument := _argument(call, CALLED_AT[name], "")) is not None:
            called.append(argument)
        for value in called:
            may_run = isinstance(value, (ast.Name, ast.Attribute, ast.Subscript)) and not self._is_text(scope, value)
            if may_run and (why := self.call(scope, ast.Call(func=value, args=[], keywords=[]))):
                return why
        for value in (*call.args, *(k.value for k in call.keywords)):
            if isinstance(value, ast.Lambda):
                if why := self.effect(_Scope(scope.file, _as_function(value)), value.body):
                    return why
                continue
            for name in sorted(self.named(scope, value)):
                found = self.definition(name)
                if found is not None and (why := self.follow(*found)):
                    return why
        return ""

    def _method(self, scope: _Scope, call: ast.Call, func: ast.Attribute) -> str:
        name, plain = func.attr, self._is_text(scope, func.value)
        if _dunder(name) and isinstance(func.value, ast.Call) and _chain(func.value.func) == "super":
            return ""  # the base classes are followed with the class
        if name in ON_OWN and not (name in METHODS and plain):
            if self.own(scope, func.value) == NOT_OWN:
                return f"{ast.unparse(func)[:40]} changes a value made elsewhere"
            return self._given(scope, call, name)
        if (
            not (plain or self._is_standard(scope, func.value)) and name in self.methods
        ):  # a class of the repository may be the one called
            if why := next((why for f, m in self.methods[name] if (why := self.follow(f, m))), ""):
                return why
            return self._given(scope, call, name)
        if name == "replace" and (plain or len(call.args) > 1 or (not call.args and call.keywords)):
            return ""
        return self._given(scope, call, name) if name in METHODS else f"{ast.unparse(func)[:40]}()"

    def _is_text(self, scope: _Scope, node: ast.expr, depth: int = 0) -> bool:
        """Known to be a string, bytes or number: a constant, text made from one, or a name bound to one."""
        if depth > 8:
            return False
        match node:
            case ast.Constant() | ast.JoinedStr():
                return True
            case ast.BinOp(left=left):
                return self._is_text(scope, left, depth + 1)
            case ast.Call(func=ast.Attribute(value=value, attr=attr)):
                return attr in ("replace", "format", "join", "strip") and self._is_text(scope, value, depth + 1)
            case ast.Name() | ast.Attribute():
                values = [self._constant(name) for name in self.named(scope, node)]
                return bool(values) and all(
                    v is not None and self._is_text(_Scope(v[0]), v[1], depth + 1) for v in values
                )
        return False

    def _is_standard(self, scope: _Scope, node: ast.expr) -> bool:
        """Known to be no instance of a repository class: made by a standard callable, or a part of such a value."""
        match node:
            case ast.Constant() | ast.JoinedStr() | ast.Dict() | ast.List() | ast.Set() | ast.Tuple():
                return True
            case ast.Call(func=func):
                named = self.named(scope, func)
                by_value = isinstance(func, ast.Attribute) and self._is_standard(scope, func.value)
                return by_value or bool(named and all(map(_pure, named)))
            case ast.Attribute(value=value):
                return self._is_standard(scope, value)
        return self._is_text(scope, node)

    def _constant(self, dotted: str) -> tuple[_File, ast.expr] | None:
        """The one value a module's top-level name is assigned."""
        file, rest = self.tree.module_of(dotted)
        values = file.values.get(rest[0], []) if file is not None and len(rest) == 1 else []
        return (file, values[0]) if len(values) == 1 and values[0] is not None else None

    def own(self, scope: _Scope, node: ast.expr, seen: frozenset[str] = frozenset()) -> int:
        """How far a value is the scope's own: DEEP, OWN or NOT_OWN."""

        def least(nodes: Iterable[ast.expr | None]) -> int:
            return min((self.own(scope, n, seen) for n in nodes if n is not None), default=DEEP)

        match node:
            case ast.Constant() | ast.JoinedStr() | ast.Compare() | ast.UnaryOp() | ast.Lambda():
                return DEEP
            case ast.BinOp() | ast.List() | ast.Tuple() | ast.Set():
                parts = [node.left, node.right] if isinstance(node, ast.BinOp) else node.elts
                return max(OWN, least(parts))
            case ast.Dict(keys=keys, values=values):
                return max(OWN, least([*keys, *values])) if None not in keys else OWN
            case ast.ListComp() | ast.SetComp() | ast.DictComp() | ast.GeneratorExp():
                return OWN
            case ast.IfExp(body=body, orelse=orelse):
                return least([body, orelse])
            case ast.BoolOp(values=values):
                return least(values)
            case ast.NamedExpr(value=value) | ast.Starred(value=value):
                return self.own(scope, value, seen)
            case ast.Subscript(value=value) | ast.Attribute(value=value):
                return DEEP if self.own(scope, value, seen) == DEEP else NOT_OWN
            case ast.Call():
                return self._made(scope, node, seen)
            case ast.Name(id=name):
                return self._own_name(scope, name, seen)
        return NOT_OWN

    def _own_name(self, scope: _Scope, name: str, seen: frozenset[str]) -> int:
        if name in seen:
            return DEEP  # `x = x.strip()`: the other values decide
        if scope.function is None:
            values = scope.file.values.get(name, [])
            known = [v for v in values if v is not None]
            if name in scope.file.names or not values or len(known) < len(values) - self._augmented(scope.file, name):
                return NOT_OWN
            return min(self.own(scope, v, seen | {name}) for v in known) if known else NOT_OWN
        if name in scope.parameters or name in scope.unknown or name not in scope.assigned:
            return NOT_OWN
        least = DEEP
        for value, iterated in scope.assigned[name]:
            own = self.own(scope, value, seen | {name})
            least = min(least, own if not iterated or own == DEEP else NOT_OWN)
        held = [value for other in scope.same(name) for value in scope.holds.get(other, ())]
        if any(self.own(scope, value, seen | {name}) != DEEP for value in held):
            return min(least, OWN)
        return least

    @staticmethod
    def _augmented(file: _File, name: str) -> int:
        return sum(
            isinstance(s, ast.AugAssign) and isinstance(s.target, ast.Name) and s.target.id == name
            for s in file.tree.body
        )

    def _made(self, scope: _Scope, call: ast.Call, seen: frozenset[str]) -> int:
        """A call's result is the caller's own when the callee makes a new value."""
        func, dotted = call.func, self.named(scope, call.func)
        if dotted:
            if dotted <= MAKERS or (dotted == {ARCHIVE} and self._in_memory(scope, call)):
                return DEEP
            return min(OWN if _pure(d) else self._returned(d, seen) for d in dotted)
        if isinstance(func, ast.Name) and not scope.binds(func.id):
            if func.id in ("open", "str", "int", "len", "repr", "bytes", "bytearray"):
                return DEEP
            if func.id in ("enumerate", "reversed", "sorted", "zip", "list", "tuple", "dict", "set"):
                given = [self.own(scope, a, seen) for a in call.args]
                return DEEP if given and min(given) == DEEP else OWN
            return NOT_OWN
        if isinstance(func, ast.Attribute):
            base = self.own(scope, func.value, seen)
            if func.attr in ("items", "keys", "values", "get", "setdefault", "pop", "read"):
                return DEEP if base == DEEP else NOT_OWN
            text = func.attr in ("decode", "encode", "format", "getvalue", "join", "replace", "split", "strip")
            return DEEP if text else OWN if func.attr == "copy" else NOT_OWN
        return NOT_OWN

    def _in_memory(self, scope: _Scope, call: ast.Call) -> bool:
        """A ZipFile over a buffer the same function made, so no file is written."""
        buffer = call.args[0] if call.args else None
        made = scope.assigned.get(buffer.id, []) if isinstance(buffer, ast.Name) else []
        return (
            bool(made)
            and self.own(scope, buffer) == DEEP
            and all(
                isinstance(v, ast.Call) and self.named(scope, v.func) == {"io.BytesIO"} and not iterated
                for v, iterated in made
            )
        )

    def _returned(self, dotted: str, seen: frozenset[str]) -> int:
        """What a repository function returns, when every `return` gives a value it made."""
        found = self.definition(dotted)
        if found is None or dotted in seen:
            return NOT_OWN
        file, node = found
        if isinstance(node, ast.ClassDef):
            return OWN
        scope = _Scope(file, node)
        returned = [n.value for n in ast.walk(node) if isinstance(n, ast.Return) and n.value is not None]
        return min((self.own(scope, value, frozenset({dotted})) for value in returned), default=NOT_OWN)

    def follow(self, file: _File, node: ast.AST) -> str:
        """Why calling a repository function, or making an instance of a class, has an effect."""
        key = (file.module, node.lineno)
        if key in self.done:
            return self.done[key]
        self.done[key] = ""  # a recursive call adds nothing of its own
        why = self._made_class(file, node) if isinstance(node, ast.ClassDef) else self._function(file, node)
        where = f"{file.module}.{file.qualname(node)}"
        self.done[key] = why and (why if " in gate." in why else f"{why} in {where}")
        return self.done[key]

    def _made_class(self, file: _File, node: ast.ClassDef) -> str:
        """An instance runs `__init__`; what else Python calls by itself (an operator, a hash, a format) may follow."""
        scope = _Scope(file)
        for decorator in node.decorator_list:
            if why := self.decorator(scope, decorator):
                return why
        for s in node.body:
            by_itself = isinstance(s, FUNCTIONS) and _dunder(s.name) and s.name not in EXPLICIT
            if by_itself and (why := self.follow(file, s)):
                return why
            if isinstance(s, ast.AnnAssign) and s.value is not None and (why := self.effect(scope, s.value)):
                return why  # a dataclass field's default_factory
        for base in node.bases:
            for name in self.named(scope, base):
                if self.definition(name) is None and not _within(name, BASES):
                    return f"base class {name}"
        for base_file, base in self.bases(file, node):
            if base is None:
                return "a base class the check cannot read"
            if why := self.follow(base_file, base):
                return why
        return ""

    def _function(self, file: _File, node: ast.AST) -> str:
        scope = _Scope(file, node)
        for decorator in node.decorator_list:
            chain = _chain(decorator)
            if chain.rpartition(".")[2] not in ("setter", "deleter") and (
                why := self.decorator(_Scope(file), decorator)
            ):
                return why
        for s in node.body:
            for n in ast.walk(s):
                if why := self._changes(scope, n) or self._makes(scope, n):
                    return why
            if why := self.effect(scope, s):
                return why
        return ""

    def _makes(self, scope: _Scope, node: ast.AST) -> str:
        """Why a def or class inside a followed function runs code as it is made."""
        if not isinstance(node, DEFINITIONS):
            return ""
        why = next((why for d in node.decorator_list if (why := self.decorator(scope, d))), "")
        return why or (self.subclassing(scope, node) if isinstance(node, ast.ClassDef) else "")

    def _changes(self, scope: _Scope, node: ast.AST) -> str:
        """Why a statement or a target of a followed function reaches outside the function."""
        match node:
            case ast.Global():
                return f"global {', '.join(node.names)}"
            case ast.Attribute(value=ast.Name(id="self"), ctx=ast.Store()) if scope.function.name in (
                "__init__",
                "__post_init__",
                "__setstate__",
            ):
                return ""
            case (
                ast.Attribute(value=value, ctx=ast.Store() | ast.Del())
                | ast.Subscript(value=value, ctx=ast.Store() | ast.Del())
            ):
                return "" if self.own(scope, value) != NOT_OWN else f"stores {ast.unparse(node)[:40]}"
            case ast.AugAssign(target=ast.Name(id=name)):
                return "" if self.own(scope, ast.Name(id=name)) != NOT_OWN else f"changes {name} in place"
            case ast.With(items=items) | ast.AsyncWith(items=items):
                for item in items:
                    if self.own(scope, item.context_expr) != DEEP:
                        return f"with {ast.unparse(item.context_expr)[:40]}"
        return ""


def _as_function(node: ast.Lambda) -> ast.FunctionDef:
    """A lambda as the def it stands for."""
    body = [ast.Return(value=node.body, lineno=node.lineno, col_offset=0)]
    return ast.FunctionDef(name="<lambda>", args=node.args, body=body, decorator_list=[], lineno=node.lineno)


class Code:
    """The files of a scope, read once. It needs the whole scope: what a name stands for, and what a call does, is read
    from the other files. A SyntaxError, naming the file, when one does not parse."""

    def __init__(self, texts: Mapping[str, str]) -> None:
        self._tree = _Tree(texts)
        self._reaches = {module: _Reach(self._tree, file) for module, file in self._tree.files.items()}
        self._reads: dict[tuple[str, str], list[tuple[str, int]]] | None = None

    def findings(self) -> list[Finding]:
        """Every breach of the rule, sorted."""
        found: set[Finding] = set()
        for reach in self._reaches.values():
            found |= {use for use in reach.uses() if isinstance(use, Finding)} | set(reach.lookups())
        sites = (f.site.partition(" ")[0].partition("::") for f in found)
        finders = {f"{module_name(path)}.{name}" for path, _, name in sites}
        changers = _Changers(self._reaches)
        effects = _Effects(self._tree, self._reaches)
        for reach in self._reaches.values():
            setup = _Setup(reach, changers)
            if reach.file.package and reach.file.test:
                found |= set(setup.package())
            elif reach.file.test:
                found |= {*reach.given_to_finders(finders), *reach.own_names(), *reach.strings()}
                found |= {*setup.module_names(), *setup.statements(reach.file.tree.body), *setup.shared()}
                found |= set(effects.module(reach.file))
        return sorted(found)

    def visible_reads(self) -> dict[tuple[str, str], list[tuple[str, int]]]:
        """(module, name) -> each (path, line) that reads a test module's name: a from-import of it, or an attribute
        of a name an import binds. With no finding in the files these are all such reads."""
        if self._reads is None:
            reads: dict[tuple[str, str], set[tuple[str, int]]] = defaultdict(set)
            for reach in self._reaches.values():
                for use in reach.uses():
                    if isinstance(use, Read):
                        reads[use.module, use.name].add((use.path, use.line))
            self._reads = {key: sorted(reads[key]) for key in sorted(reads)}
        return self._reads

    def function(self, path: str, qualname: str) -> ast.AST | None:
        """The function or class of a file at a site's qualname; None when the file or the function is not there."""
        file = self._tree.files.get(module_name(path))
        nodes = file.nodes if file is not None else []
        return next((n for n in nodes if isinstance(n, DEFINITIONS) and file.qualname(n) == qualname), None)


def findings(texts: Mapping[str, str]) -> list[Finding]:
    """Every breach of the rule in `texts` (path -> source), sorted."""
    return Code(texts).findings()


def visible_reads(texts: Mapping[str, str]) -> dict[tuple[str, str], list[tuple[str, int]]]:
    """(module, name) -> each (path, line) of `texts` that reads a test module's name."""
    return Code(texts).visible_reads()


def sites(text: str) -> list[str]:
    """The listed sites: the targets of tools/allowlists/testreach.json's text. A ValueError when it is malformed."""
    return [entry.target for entry in allowlists.load(text, RULE).entries]


def waived(found: Sequence[Finding], listed: Collection[str]) -> tuple[list[Finding], list[str]]:
    """(the findings no listed site waives, the listed sites that waive nothing)."""
    live = [f for f in found if not f.site or f.site not in listed]
    used = {f.site for f in found}
    return live, sorted(site for site in set(listed) if site not in used)
