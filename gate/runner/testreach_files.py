"""The files the reach rule (gate/runner/testreach.py) judges, read once: each module's tree, what every name an import
binds stands for, and what a dotted name means once the modules it goes through are followed. It holds no clause."""

import ast
import dataclasses
import warnings
from collections import defaultdict
from collections.abc import Iterable, Iterator, Mapping

INIT = "__init__.py"
DRIVERS = "gate/proofs/drivers/"


def words(text: str) -> frozenset[str]:
    return frozenset(text.split())


# Modules that find modules, frames or objects by name, or run program text: every name of one is refused, so a name
# added to it later is too.
FINDERS = words(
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
    "timeit.default_timer",  # the clock time.perf_counter
)
# Modules with a lookup among ordinary names: refused as a value, and their private names refused.
HOLDERS = frozenset({"builtins", "operator", "sys", "unittest", "unittest.mock"})
HOLDERS_ALLOWED = frozenset({"sys.__stderr__", "sys.__stdin__", "sys.__stdout__"})
# The names above that a chain from an unknown value is followed at: `self.git.sys.modules`. The others are common
# attribute names (`run.code`, `self.trace`).
WALKED = frozenset({"builtins", "importlib", "inspect", "pickle", "pkgutil", "runpy", "sys"})
MUTATORS = words(
    "__delitem__ __iadd__ __ior__ __setitem__ add append appendleft clear difference_update discard extend "
    "extendleft insert intersection_update pop popitem popleft remove reverse rotate setdefault sort "
    "symmetric_difference_update update"
)
TAKERS = words(
    "__delitem__ clear difference_update discard intersection_update pop popitem popleft remove reverse rotate sort"
)
FUNCTIONS = (ast.FunctionDef, ast.AsyncFunctionDef)
DEFINITIONS = (*FUNCTIONS, ast.ClassDef)
COMPREHENSIONS = (ast.ListComp, ast.SetComp, ast.DictComp, ast.GeneratorExp)
MAIN_TEST = ast.dump(ast.parse('__name__ == "__main__"', mode="eval").body)
MAIN_BODIES = tuple(
    [ast.dump(s) for s in ast.parse(text).body] for text in ("unittest.main()", "import unittest\nunittest.main()")
)
TOP = "<module>"  # the qualname of module-level code in a site


@dataclasses.dataclass(frozen=True, order=True)
class Finding:
    path: str
    line: int
    clause: str
    text: str
    site: str = ""  # "<path>::<qualname> <lookup>" for clause 3, the one clause a listed site waives

    def __str__(self) -> str:
        return f"{self.path}:{self.line}: {self.text}"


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


def within(dotted: str, names: Iterable[str]) -> str:
    """The longest of `names` that `dotted` is, or is inside of; "" when there is none."""
    return max((n for n in names if dotted == n or dotted.startswith(n + ".")), key=len, default="")


def is_dunder(name: str) -> bool:
    return len(name) > 4 and name.startswith("__") and name.endswith("__")


def argument_of(call: ast.Call, position: int, keyword: str) -> ast.expr | None:
    if len(call.args) > position and not any(isinstance(a, ast.Starred) for a in call.args[: position + 1]):
        return call.args[position]
    return next((k.value for k in call.keywords if k.arg == keyword), None)


def evaluated_outside(node: ast.AST) -> list[ast.expr]:
    """The expressions of a def, class or lambda that the scope it stands in evaluates."""
    if isinstance(node, ast.ClassDef):
        return [*node.decorator_list, *node.bases, *(k.value for k in node.keywords)]
    defaults = [*node.args.defaults, *(d for d in node.args.kw_defaults if d is not None)]
    return defaults if isinstance(node, ast.Lambda) else [*node.decorator_list, *defaults]


def bindings(node: ast.AST) -> Iterator[tuple[str, ast.AST]]:
    """(name, the node that binds it) for every name the statement binds in its own scope, at any depth of `if`,
    `try` and `with`, never inside a nested scope but for a walrus in a comprehension."""
    stack = [node]
    while stack:
        n = stack.pop()
        if isinstance(n, (*DEFINITIONS, ast.Lambda)):
            if not isinstance(n, ast.Lambda):
                yield n.name, n
            stack += evaluated_outside(n)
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


def chain_of(node: ast.expr) -> str:
    """`a.b.c` as text; "" for anything that is not a name and attributes of it."""
    match node:
        case ast.Name(id=name):
            return name
        case ast.Attribute(value=value, attr=attr):
            base = chain_of(value)
            return base and f"{base}.{attr}"
    return ""


def root_of(node: ast.expr) -> ast.Name | None:
    """The name an attribute or subscript chain starts from; a call's result starts from none."""
    while isinstance(node, (ast.Attribute, ast.Subscript)):
        node = node.value
    return node if isinstance(node, ast.Name) else None


def put_in(method: str, call: ast.Call) -> list[ast.expr]:
    """What a call of a method of MUTATORS puts in its object: neither a key or a place, nor what it takes out."""
    if method in TAKERS:
        return []
    values = [*call.args, *(k.value for k in call.keywords)]
    return values[1:] if method in ("__setitem__", "insert", "setdefault") else values


class File:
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
            for name, node in bindings(statement):
                value = self._value(statement, name)
                self.values[name].append(value)
                alias = chain_of(value) if value is not None else ""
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


class Tree:
    """Every file in scope, and what a dotted name stands for."""

    def __init__(self, texts: Mapping[str, str]) -> None:
        self.files = {f.module: f for f in (File(p, texts[p]) for p in sorted(texts) if in_scope(p))}
        self.tests = {m for m, f in self.files.items() if f.test and not f.package}
        self.test_modules = sorted(
            m for m in self.tests if m.rpartition(".")[2].startswith("test_")
        )  # no support module
        directories = {m.rpartition(".")[0] for m, f in self.files.items() if f.test and not f.package}
        self.packages = directories | {m for m, f in self.files.items() if f.test and f.package}  # of test code
        under = self.tests | self.packages
        self.holding = self.packages | {m.rsplit(".", k)[0] for m in under for k in range(1, m.count(".") + 1)}
        self.stems = {m.rpartition(".")[2] for m in self.tests}
        prefixes = {m.rsplit(".", k)[0] for m in self.files for k in range(1, m.count(".") + 1)}
        self.known = set(self.files) | prefixes

    def module_of(self, dotted: str) -> tuple[File | None, list[str]]:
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

    def family(self, file: File, node: ast.ClassDef) -> list[tuple[File, ast.ClassDef]]:
        """A class and the base classes of it the files hold, each after the classes that name it."""
        found, todo = [], [(file, node)]
        while todo:
            here, cls = todo.pop(0)
            if (here, cls) in found:
                continue
            found.append((here, cls))
            for base in cls.bases:
                head, _, rest = chain_of(base.value if isinstance(base, ast.Subscript) else base).partition(".")
                named = here.names.get(head, {f"{here.module}.{head}"} if head in here.defs else set())
                for dotted in sorted(c for n in named for c in self.canonical(f"{n}.{rest}" if rest else n)):
                    module, names = self.module_of(dotted)
                    if module is not None and names and isinstance(cls := module.defs.get(names[0]), ast.ClassDef):
                        todo.append((module, cls))
        return found

    def is_test_name(self, dotted: str) -> str:
        """The test module or test package `dotted` is, or names something in; "" when it is neither."""
        return within(dotted, self.tests | self.packages)


class Scope:
    """Where an expression is evaluated: at the top of a module (`function` None), or in a function being followed."""

    def __init__(self, file: File, function: ast.AST | None = None) -> None:
        self.file, self.function = file, function
        self.parameters: set[str] = set()
        self.nested: set[str] = set()
        self.assigned: dict[str, list[tuple[ast.expr, bool]]] = defaultdict(list)  # name -> (value, iterated over)
        self.unknown: set[str] = set()  # names bound in a form whose value is not followed
        self.holds: dict[str, list[ast.expr]] = defaultdict(list)  # name -> what is put in its value
        if function is None:
            return
        self.parameters = {a.arg for a in ast.walk(function.args) if isinstance(a, ast.arg)}
        body = function.body if isinstance(function.body, list) else [function.body]  # a lambda's is one expression
        for node in (n for s in body for n in ast.walk(s)):
            self._bind(node)

    def _bind(self, node: ast.AST) -> None:
        match node:
            case ast.Call(func=ast.Attribute(value=value, attr=attr)) if attr in MUTATORS:
                if (root := root_of(value)) is not None:
                    self.holds[root.id] += put_in(attr, node)
            case ast.AugAssign(target=target, value=value):
                if (root := root_of(target)) is not None:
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
        elif (root := root_of(target)) is not None:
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
