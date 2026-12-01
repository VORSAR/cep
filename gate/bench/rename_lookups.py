"""The Python proof's lookup refusals (design note §3.6): exception classes (the owner's strict rule), printed names
(DQ-9), computed attribute lookups (NR-5) and a top-level name looked up on its module, hooks and dunders, argparse
dests, and a star import, relative import or module __getattr__ in a module that refers to a renamed object."""

import ast
import builtins
import collections
import dataclasses
import importlib
import sys
from collections.abc import Callable, Iterator

from gate.bench import renamecheck

LOOKUP_BUILTINS = frozenset({"getattr", "setattr", "hasattr", "delattr"})
GETTER_FACTORIES = frozenset({"attrgetter", "methodcaller"})
PRINTING_BUILTINS = frozenset({"repr", "str", "print", "ascii", "format"})

# Standard-library modules a base-class lookup never imports (importing them acts).
UNIMPORTED_STDLIB = frozenset({"antigravity", "this"})

DEFINITIONS = (ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)

# The references of the expressions that stand for what a from-import binds (RepoClasses.bound_to); no module's name.
FROM_IMPORTS = ""

type References = dict[ast.expr, renamecheck.Reference]


@dataclasses.dataclass(frozen=True, order=True)
class Lookup:
    """One non-literal attribute lookup: where it is, its name's literal prefix and suffix (both empty: every
    spelling), and its receiver (None for attrgetter and methodcaller)."""

    path: str
    line: int
    column: int
    module: str
    prefix: str
    suffix: str
    receiver: ast.expr | None = dataclasses.field(default=None, compare=False)

    def matches(self, spelling: str) -> bool:
        return (
            len(spelling) >= len(self.prefix) + len(self.suffix)
            and spelling.startswith(self.prefix)
            and spelling.endswith(self.suffix)
        )


@dataclasses.dataclass
class RepoClasses:
    """Every class of the index with its repo bases, its standard-library bases and its count of bases neither
    resolves, every module's references, and the expressions that type each binding and those it is bound to (each with
    the module it stands in)."""

    index: dict[str, renamecheck.PyModule]
    refs: dict[str, References]
    nodes: dict[renamecheck.Binding, ast.ClassDef]
    repo_bases: dict[renamecheck.Binding, list[renamecheck.Binding]]
    stdlib_bases: dict[renamecheck.Binding, list[object]]
    unresolved_bases: dict[renamecheck.Binding, int]
    typed_by: dict[renamecheck.Binding, list[tuple[str, ast.expr]]] = dataclasses.field(default_factory=dict)
    bound_to: dict[renamecheck.Binding, list[tuple[str, ast.expr]]] = dataclasses.field(default_factory=dict)

    def ancestors(self, cls: renamecheck.Binding) -> list[renamecheck.Binding]:
        found: list[renamecheck.Binding] = []
        pending = list(self.repo_bases.get(cls, []))
        while pending:
            base = pending.pop(0)
            if base not in found and base != cls:
                found.append(base)
                pending.extend(self.repo_bases.get(base, []))
        return found

    def hierarchy(self, cls: renamecheck.Binding) -> frozenset[renamecheck.Binding]:
        """The class, its repo bases and its repo subclasses."""
        subclasses = {other for other in self.nodes if cls in self.ancestors(other)}
        return frozenset({cls, *self.ancestors(cls), *subclasses})

    def stdlib_of(self, cls: renamecheck.Binding) -> list[object]:
        """The standard-library bases of the class and of its repo bases."""
        return [b for c in (cls, *self.ancestors(cls)) for b in self.stdlib_bases.get(c, [])]

    def is_exception(self, cls: renamecheck.Binding) -> bool:
        """A class deriving from BaseException, or with a base neither the repo nor the standard library resolves."""
        if any(self.unresolved_bases.get(c, 0) for c in (cls, *self.ancestors(cls))):
            return True
        return any(isinstance(b, type) and issubclass(b, BaseException) for b in self.stdlib_of(cls))


def lookup_refusals(
    index: dict[str, renamecheck.PyModule],
    rmap: renamecheck.RenameMap,
    resolved: list[tuple[int, renamecheck.Binding]],
) -> list[str]:
    """The §3.6 refusals of every resolved py[] entry, in entry order: exception class or printed name, computed
    lookup (member, then module), hook or dunder, argparse dest, refused import."""
    repo = _repo_classes(index)
    lookups = sorted(lookup for name in sorted(index) for lookup in _lookups(repo, index[name]))
    refused: list[str] = []
    for i, binding in resolved:
        entry = rmap.py[i]
        key = f"{entry.module}:{entry.object}"
        old, new = binding.name, entry.to
        owner = _owner_class(repo, binding)
        if binding.holder < 0 and binding in repo.nodes and repo.is_exception(binding):
            refused.append(f"py[{i}]: {key} is an exception class; exception classes are not renamed this sprint")
        elif printed := _printed_at(repo, binding, owner):
            refused.append(f"py[{i}]: {key}: its name is printed at {printed}")
        if owner is not None and (at := _member_lookup_at(repo, lookups, owner, old, new)):
            refused.append(f"py[{i}]: {key} ({old} or {new}) may be reached by a non-literal lookup at {at}")
        if binding.scope == () and binding.holder < 0 and (at := _module_lookup_at(repo, lookups, binding, new)):
            refused.append(f"py[{i}]: {key} may be looked up on its module at {at}")
        if owner is not None and (base := _overridden(repo, owner, old, new)):
            refused.append(f"py[{i}]: {key} overrides {base}")
        if owner is not None and (dest := _argparse_dest(repo, owner, old, new)):
            refused.append(f'py[{i}]: {key}: "{dest}" is an argparse dest; a CLI change is not a rename')
        for module, kind, at in _refused_imports(repo, binding, owner):
            refused.append(f"py[{i}]: {key}: {module} has a {kind} at {at}")
    return refused


# The class index.


def _walk_scoped(tree: ast.AST) -> Iterator[tuple[ast.AST, tuple[str, ...]]]:
    """Every node of tree with the path of the defs and classes around it, in source order."""
    stack: list[tuple[ast.AST, tuple[str, ...]]] = [(tree, ())]
    while stack:
        node, scope = stack.pop()
        yield node, scope
        inner = (*scope, node.name) if isinstance(node, DEFINITIONS) else scope
        stack.extend((child, inner) for child in reversed(list(ast.iter_child_nodes(node))))


def _import_aliases(module: renamecheck.PyModule) -> dict[str, str]:
    """Each name an absolute import binds anywhere in the module, mapped to the dotted name it imports."""
    aliases: dict[str, str] = {}
    for node in ast.walk(module.tree):
        if isinstance(node, ast.Import):
            for alias in node.names:
                root = alias.name.partition(".")[0]
                aliases[alias.asname or root] = alias.name if alias.asname else root
        elif isinstance(node, ast.ImportFrom) and node.level == 0 and node.module:
            for alias in node.names:
                aliases[alias.asname or alias.name] = f"{node.module}.{alias.name}"
    return aliases


def _dotted(expr: ast.expr, aliases: dict[str, str]) -> str:
    """The dotted name an expression spells through the module's imports; a builtins name as builtins.<name>."""
    if isinstance(expr, ast.Subscript):
        return _dotted(expr.value, aliases)
    if isinstance(expr, ast.Attribute):
        head = _dotted(expr.value, aliases)
        return f"{head}.{expr.attr}" if head else ""
    if isinstance(expr, ast.Name):
        if expr.id in aliases:
            return aliases[expr.id]
        return f"builtins.{expr.id}" if hasattr(builtins, expr.id) else ""
    return ""


def _stdlib_object(dotted: str) -> object | None:
    """The standard-library object a dotted name denotes, imported; None when it is not one."""
    parts = dotted.split(".")
    if not dotted or parts[0] not in sys.stdlib_module_names or parts[0] in UNIMPORTED_STDLIB:
        return None
    for split in range(len(parts), 0, -1):
        try:
            found: object = importlib.import_module(".".join(parts[:split]))
        except ImportError, Warning:
            continue
        try:
            for name in parts[split:]:
                found = getattr(found, name)
        except AttributeError:
            return None
        return found
    return None


def _repo_classes(index: dict[str, renamecheck.PyModule]) -> RepoClasses:
    refs = {name: renamecheck.references(index, name) for name in sorted(index)}
    repo = RepoClasses(index, refs, {}, {}, {}, {})
    for name in sorted(index):
        for node, scope in _walk_scoped(index[name].tree):
            if isinstance(node, ast.ClassDef):
                repo.nodes[renamecheck.Binding(name, scope, node.name)] = node
    for cls, node in sorted(repo.nodes.items()):
        aliases = _import_aliases(index[cls.module])
        for base in node.bases:
            target = refs[cls.module].get(base.value if isinstance(base, ast.Subscript) else base)
            if isinstance(target, renamecheck.Binding) and target in repo.nodes:
                repo.repo_bases.setdefault(cls, []).append(target)
                continue
            found = _stdlib_object(_dotted(base, aliases))
            if found is None:
                repo.unresolved_bases[cls] = repo.unresolved_bases.get(cls, 0) + 1
            else:
                repo.stdlib_bases.setdefault(cls, []).append(found)
    for name in sorted(index):
        for binding, exprs in _type_evidence(repo, name).items():
            repo.typed_by.setdefault(binding, []).extend((name, e) for e in exprs)
        for node in ast.walk(index[name].tree):
            for target, value in _bindings_made(node):
                bound = refs[name].get(target)
                if isinstance(bound, renamecheck.Binding):
                    repo.bound_to.setdefault(bound, []).extend((name, v) for v in _possible_values(value))
    refs[FROM_IMPORTS] = {}
    for name in sorted(index):
        for bound, imported in _module_names_imported(index[name]):
            stand_in = ast.Name(id=imported.name)
            refs[FROM_IMPORTS][stand_in] = imported
            repo.bound_to.setdefault(bound, []).append((FROM_IMPORTS, stand_in))
    return repo


def _module_names_imported(
    module: renamecheck.PyModule,
) -> Iterator[tuple[renamecheck.Binding, renamecheck.Binding]]:
    """Each module-level name a from-import of the module binds (in a try or an if too), with the name it imports."""
    for node, scope in _walk_scoped(module.tree):
        if isinstance(node, ast.ImportFrom) and scope == ():
            source = _relative_source(module, node)
            for alias in node.names:
                bound = renamecheck.Binding(module.module, (), alias.asname or alias.name)
                yield bound, renamecheck.Binding(source, (), alias.name)


def _possible_values(expr: ast.expr) -> list[ast.expr]:
    """The expressions whose value expr may have: each arm of a conditional, each operand of and/or, a := value."""
    match expr:
        case ast.IfExp(body=body, orelse=orelse):
            parts = [body, orelse]
        case ast.BoolOp(values=values):
            parts = values
        case ast.NamedExpr(value=value):
            parts = [value]
        case _:
            return [expr]
    return [value for part in parts for value in _possible_values(part)]


def _unpacked(target: ast.expr, value: ast.expr) -> list[tuple[ast.expr, ast.expr]]:
    """Each name an assignment of value to target binds, with what it is bound to: a display unpacked by position."""
    if not isinstance(target, (ast.Tuple, ast.List)):
        return [(target, value)]
    if not isinstance(value, (ast.Tuple, ast.List)) or len(target.elts) != len(value.elts):
        return []
    return [pair for t, v in zip(target.elts, value.elts, strict=True) for pair in _unpacked(t, v)]


def _bindings_made(node: ast.AST) -> list[tuple[ast.expr, ast.expr]]:
    """Each (target, value) a node binds: an assignment, a :=, a type alias, a for or a comprehension over a display."""
    match node:
        case ast.Assign(targets=targets, value=value):
            return [pair for target in targets for pair in _unpacked(target, value)]
        case (
            ast.AnnAssign(target=target, value=ast.expr() as value)
            | ast.NamedExpr(target=target, value=value)
            | ast.TypeAlias(name=target, value=value)
        ):
            return [(target, value)]
        case (
            ast.For(target=target, iter=ast.Tuple(elts=elts) | ast.List(elts=elts) | ast.Set(elts=elts))
            | ast.comprehension(target=target, iter=ast.Tuple(elts=elts) | ast.List(elts=elts) | ast.Set(elts=elts))
        ):
            return [pair for value in elts for pair in _unpacked(target, value)]
    return []


def _origins(repo: RepoClasses, module: str, expr: ast.expr) -> list[tuple[str, ast.expr]]:
    """Every expression, with its module, whose value expr may have, through the names bound to one another. A name
    bound more than once has every value it is ever bound to (stricter: the order of the bindings is not judged)."""
    found: list[tuple[str, ast.expr]] = []
    pending = [(module, value) for value in _possible_values(expr)]
    followed: set[renamecheck.Binding] = set()
    while pending:
        where, value = pending.pop(0)
        found.append((where, value))
        target = repo.refs[where].get(value)
        if isinstance(target, renamecheck.Binding) and target not in followed:
            followed.add(target)
            pending.extend(repo.bound_to.get(target, []))
    return found


def _owner_class(repo: RepoClasses, binding: renamecheck.Binding) -> renamecheck.Binding | None:
    """The class whose member the binding is; None for a module-level name, a nested def or a local."""
    if binding.holder >= 0 or not binding.scope:
        return None
    owner = renamecheck.Binding(binding.module, binding.scope[:-1], binding.scope[-1])
    return owner if owner in repo.nodes else None


def _refers(repo: RepoClasses, module: str, family: frozenset[renamecheck.Binding]) -> bool:
    """Whether the module defines or names one of the bindings."""
    if any(b.module == module for b in family):
        return True
    return any(ref in family for ref in repo.refs[module].values())


# Values a module formats (DQ-9).


def _type_evidence(repo: RepoClasses, module: str) -> dict[renamecheck.Binding, list[ast.expr]]:
    """Each binding of the module with the expressions that type it: a parameter's or a name's annotation, the callee
    of a call assigned to it (directly or by with … as), and an except clause's type."""
    refs = repo.refs[module]
    evidence: dict[renamecheck.Binding, list[ast.expr]] = {}
    for node, scope in _walk_scoped(repo.index[module].tree):
        pairs: list[tuple[renamecheck.Reference | None, ast.expr | None]] = []
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            arguments = [*node.args.posonlyargs, *node.args.args, *node.args.kwonlyargs]
            function = (*scope, node.name)
            pairs = [(renamecheck.Binding(module, function, a.arg, 0), a.annotation) for a in arguments]
        elif isinstance(node, ast.AnnAssign):
            pairs = [(refs.get(node.target), node.annotation)]
        elif isinstance(node, ast.Assign) and isinstance(node.value, ast.Call):
            pairs = [(refs.get(t), node.value.func) for t in node.targets]
        elif isinstance(node, ast.withitem) and isinstance(node.context_expr, ast.Call) and node.optional_vars:
            pairs = [(refs.get(node.optional_vars), node.context_expr.func)]
        elif isinstance(node, ast.ExceptHandler) and node.name:
            pairs = [(renamecheck.Binding(module, scope, node.name, 0 if scope else -1), node.type)]
        for target, expr in pairs:
            if isinstance(target, renamecheck.Binding) and expr is not None:
                evidence.setdefault(target, []).append(expr)
    return evidence


def _names_any(repo: RepoClasses, module: str, expr: ast.expr, family: frozenset[renamecheck.Binding]) -> bool:
    """Whether the expression names one of the classes anywhere, directly or through a name bound to it."""
    pending = [(module, expr)]
    followed: set[ast.expr] = set()
    while pending:
        where, whole = pending.pop()
        for part in (part for part in ast.walk(whole) if isinstance(part, ast.expr) and part not in followed):
            followed.add(part)
            for origin_module, origin in _origins(repo, where, part):
                if repo.refs[origin_module].get(origin) in family:
                    return True
                pending.append((origin_module, origin))
    return False


def _receiver_class(repo: RepoClasses, binding: renamecheck.Binding) -> renamecheck.Binding | None:
    """The class whose method's first parameter (self or cls) the binding is."""
    if binding.holder != 0 or len(binding.scope) < 2:
        return None
    owner = renamecheck.Binding(binding.module, binding.scope[:-2], binding.scope[-2])
    node = repo.nodes.get(owner)
    if node is None:
        return None
    for method in node.body:
        if isinstance(method, (ast.FunctionDef, ast.AsyncFunctionDef)) and method.name == binding.scope[-1]:
            static = any(isinstance(d, ast.Name) and d.id == "staticmethod" for d in method.decorator_list)
            arguments = [*method.args.posonlyargs, *method.args.args]
            if not static and arguments and arguments[0].arg == binding.name:
                return owner
    return None


def _can_be(repo: RepoClasses, module: str, expr: ast.expr, family: frozenset[renamecheck.Binding]) -> bool:
    """Whether the value of expr can be one of the classes, or an instance of one."""
    if isinstance(expr, ast.Call):
        return any(repo.refs[m].get(callee) in family for m, callee in _origins(repo, module, expr.func))
    target = repo.refs[module].get(expr)
    if not isinstance(target, renamecheck.Binding):
        return False
    if target in family or _receiver_class(repo, target) in family:
        return True
    return any(_names_any(repo, where, e, family) for where, e in repo.typed_by.get(target, []))


def _is_builtin(refs: References, func: ast.expr, names: frozenset[str]) -> bool:
    return isinstance(func, ast.Name) and func.id in names and not isinstance(refs.get(func), renamecheck.Binding)


TYPE_BUILTIN = frozenset({"type"})
GETATTR_BUILTIN = frozenset({"getattr"})


def _printed_values(refs: References, node: ast.AST) -> list[ast.expr]:
    """The values a node formats into text: type(x).__name__, x.__class__.__name__, x.__name__ and getattr(x,
    "__name__") (each also with __qualname__), repr/str/format/print(x), {x}, {x!r}, '%r'/'%s' % x, '{}'.format(x), and
    a name __qualname__ (the class's own in its body)."""
    match node:
        case ast.Attribute(attr="__name__" | "__qualname__", value=ast.Call(func=func, args=[value])) if _is_builtin(
            refs, func, TYPE_BUILTIN
        ):
            return [value]
        case ast.Attribute(attr="__name__" | "__qualname__", value=ast.Attribute(attr="__class__", value=value)):
            return [value]
        case ast.Attribute(attr="__name__" | "__qualname__", value=value):
            return [value]
        case ast.Call(func=func, args=[value, ast.Constant(value="__name__" | "__qualname__"), *_]) if _is_builtin(
            refs, func, GETATTR_BUILTIN
        ):
            return [value]
        case ast.Name(id="__qualname__", ctx=ast.Load()):
            return [node]
        case ast.Call(func=func, args=args) if _is_builtin(refs, func, PRINTING_BUILTINS):
            return list(args)
        case ast.Call(func=ast.Attribute(attr="format", value=ast.Constant(value=str())), args=args, keywords=kws):
            return [*args, *(k.value for k in kws)]
        case ast.FormattedValue(value=value):
            return [value]
        case ast.BinOp(op=ast.Mod(), left=ast.Constant(value=str()), right=right):
            return list(right.elts) if isinstance(right, ast.Tuple) else [right]
    return []


def _reads_name_alone(refs: References, node: ast.AST) -> bool:
    """Whether the node reads a value's __name__, which names no object around it."""
    match node:
        case ast.Attribute(attr="__name__"):
            return True
        case ast.Call(func=func, args=[_, ast.Constant(value="__name__"), *_]):
            return _is_builtin(refs, func, GETATTR_BUILTIN)
    return False


def _class_read_of(refs: References, expr: ast.expr) -> ast.expr | None:
    """The x of type(x) and x.__class__."""
    match expr:
        case ast.Call(func=func, args=[instance]) if _is_builtin(refs, func, TYPE_BUILTIN):
            return instance
        case ast.Attribute(attr="__class__", value=instance):
            return instance
    return None


def _display_elements(expr: ast.expr) -> list[ast.expr]:
    """The elements a display or a comprehension shows when printed (a dict's keys and values); a starred one and a **
    stand for the elements of what they spread."""
    match expr:
        case ast.Tuple(elts=elts) | ast.List(elts=elts) | ast.Set(elts=elts):
            return list(elts)
        case ast.Dict(keys=keys, values=values):
            return [*(key for key in keys if key is not None), *values]
        case ast.ListComp(elt=elt) | ast.SetComp(elt=elt):
            return [elt]
        case ast.DictComp(key=key, value=value):
            return [key, value]
    return []


def _printed_parts(repo: RepoClasses, module: str, expr: ast.expr) -> list[tuple[str, ast.expr]]:
    """Every expression, with its module, whose value a print of expr may show: its origins, and each element of a
    display among them. What a starred expression spreads is followed, its value itself is not shown."""
    found: list[tuple[str, ast.expr]] = []
    pending = [(module, expr)]
    followed: set[tuple[ast.expr, bool]] = set()
    while pending:
        where, part = pending.pop(0)
        starred = isinstance(part, ast.Starred)
        for origin_module, origin in _origins(repo, where, part.value if isinstance(part, ast.Starred) else part):
            if (origin, starred) in followed:
                continue
            followed.add((origin, starred))
            elements = _display_elements(origin)
            if isinstance(origin, ast.GeneratorExp) and starred:
                elements = [origin.elt]
            if not starred:
                found.append((origin_module, origin))
            pending.extend((origin_module, element) for element in elements)
    return found


def _spells(expr: ast.expr, name: str) -> bool:
    return (isinstance(expr, ast.Name) and expr.id == name) or (isinstance(expr, ast.Attribute) and expr.attr == name)


def _is_record(repo: RepoClasses, cls: renamecheck.Binding) -> bool:
    """A dataclass (any decorator spelled dataclass, called or not) or a NamedTuple subclass."""
    node = repo.nodes[cls]
    decorators = [d.func if isinstance(d, ast.Call) else d for d in node.decorator_list]
    return any(_spells(d, "dataclass") for d in decorators) or any(_spells(b, "NamedTuple") for b in node.bases)


def _is_function_def(repo: RepoClasses, binding: renamecheck.Binding) -> bool:
    """Whether the binding is a def statement's name (not a class, a parameter or an assigned name)."""
    return binding.holder < 0 and any(
        isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef))
        and node.name == binding.name
        and scope == binding.scope
        for node, scope in _walk_scoped(repo.index[binding.module].tree)
    )


def _is_property(node: ast.AST) -> bool:
    """A def read as a value, never printed as a function: a property, its setter or deleter, a cached_property."""
    return isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)) and any(
        _spells(decorator, spelling)
        for decorator in node.decorator_list
        for spelling in ("property", "cached_property", "setter", "getter", "deleter")
    )


def _suspends(node: ast.AST) -> bool:
    """A def whose call gives a generator or a coroutine: an async def, or one that yields in its own scope."""
    if isinstance(node, ast.AsyncFunctionDef):
        return True
    if not isinstance(node, ast.FunctionDef):
        return False
    pending: list[ast.AST] = list(node.body)
    while pending:
        part = pending.pop()
        if isinstance(part, (ast.Yield, ast.YieldFrom)):
            return True
        if not isinstance(part, (*DEFINITIONS, ast.Lambda)):
            pending.extend(ast.iter_child_nodes(part))
    return False


def _is_shown_def(node: ast.AST) -> bool:
    """A class or a def whose name a print of it shows: not a property, unless its value is a generator."""
    return isinstance(node, DEFINITIONS) and (_suspends(node) or not _is_property(node))


def _nodes_inside(repo: RepoClasses, binding: renamecheck.Binding) -> Iterator[tuple[ast.AST, tuple[str, ...]]]:
    """Every node inside the class or function the binding names, with its scope."""
    outer = (*binding.scope, binding.name)
    for node, scope in _walk_scoped(repo.index[binding.module].tree):
        if scope[: len(outer)] == outer:
            yield node, scope


def _methods(
    repo: RepoClasses, family: frozenset[renamecheck.Binding], chosen: Callable[[ast.AST], bool]
) -> frozenset[str]:
    """The names of the chosen defs the classes' bodies hold."""
    return frozenset(
        node.name
        for cls in family
        for node in repo.nodes[cls].body
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)) and chosen(node)
    )


def _standard_methods(repo: RepoClasses, family: frozenset[renamecheck.Binding]) -> frozenset[str]:
    """The methods the classes inherit from the standard library (object's, a NamedTuple's included), without the names
    a class body binds to data."""
    bases: list[type] = [object] if family else []
    bases.extend(b for cls in family for b in repo.stdlib_bases.get(cls, []) if isinstance(b, type))
    if any(_spells(base, "NamedTuple") for cls in family for base in repo.nodes[cls].bases):
        bases.append(collections.namedtuple("_Fields", ()))
    methods = {
        name
        for base in bases
        for cls in base.__mro__
        for name, member in vars(cls).items()
        if callable(member) or isinstance(member, (classmethod, staticmethod))
    }
    data: set[str] = set()
    for node in (node for cls in family for node in repo.nodes[cls].body):
        if isinstance(node, (ast.Assign, ast.AnnAssign)):
            targets = node.targets if isinstance(node, ast.Assign) else [node.target]
            data.update(target.id for target in targets if isinstance(target, ast.Name))
    return frozenset(methods - data)


@dataclasses.dataclass(frozen=True)
class PrintedObject:
    """What a printed value must not be: the renamed class or function itself (none for a record's field), a value of
    its classes, and, where the whole __qualname__ shows, an object defined inside it (a class, a def, a lambda, a
    generator expression, a class body's own __qualname__), a value of a class defined inside it, or a bound method of
    one of these values (its repr names the value's class). The renamed method itself is also seen through a value of
    its owners. A call of a suspending def (a generator or a coroutine)
    shows what the def itself shows."""

    itself: renamecheck.Binding | None
    owners: frozenset[renamecheck.Binding]
    family: frozenset[renamecheck.Binding]
    inside: frozenset[renamecheck.Binding]
    expressions_inside: frozenset[ast.AST]
    inside_family: frozenset[renamecheck.Binding]
    bound_methods: frozenset[str]
    suspending: frozenset[renamecheck.Binding]
    suspending_methods: frozenset[str]

    def shown_by(self, repo: RepoClasses, module: str, value: ast.expr, name_only: bool) -> bool:
        """Whether printing value (its __name__ alone when name_only) shows the renamed name."""
        refs = repo.refs[module]
        families = self.family if name_only else self.family | self.inside_family
        if (instance := _class_read_of(refs, value)) is not None:
            return any(_can_be(repo, m, v, families) for m, v in _origins(repo, module, instance))
        if not name_only and value in self.expressions_inside:
            return True
        if _can_be(repo, module, value, families):
            return True
        if isinstance(value, ast.Call):
            callees = _origins(repo, module, value.func)
            return any(self._names(repo, m, c, name_only, self.suspending, self.suspending_methods) for m, c in callees)
        functions = self.inside if self.itself is None else self.inside | {self.itself}
        return self._names(repo, module, value, name_only, functions, self.bound_methods)

    def _names(
        self,
        repo: RepoClasses,
        module: str,
        value: ast.expr,
        name_only: bool,
        functions: frozenset[renamecheck.Binding],
        methods: frozenset[str],
    ) -> bool:
        """Whether value is one of the functions, or one of the methods of a value of the classes."""
        target = repo.refs[module].get(value)
        if target in functions:
            return not name_only or target == self.itself
        if (
            self.itself in functions
            and not isinstance(target, renamecheck.Binding)
            and isinstance(value, ast.Attribute)
        ):
            receivers = _origins(repo, module, value.value) if value.attr == self.itself.name else []
            if any(_can_be(repo, m, v, self.owners) for m, v in receivers):
                return True
        if name_only or not isinstance(value, ast.Attribute) or value.attr not in methods:
            return False
        receiver = repo.refs[module].get(value.value)
        if receiver in repo.nodes and receiver != self.itself:
            return False
        families = self.family | self.inside_family
        return any(_can_be(repo, m, v, families) for m, v in _origins(repo, module, value.value))


def _printed_object(
    repo: RepoClasses, binding: renamecheck.Binding, owner: renamecheck.Binding | None
) -> PrintedObject | None:
    """What shows the binding's name when printed; None when nothing does."""
    none: frozenset[renamecheck.Binding] = frozenset()
    if binding.holder < 0 and binding in repo.nodes and not repo.is_exception(binding):
        return _printed_definition(repo, binding, repo.hierarchy(binding))
    family = repo.hierarchy(owner) if owner is not None and _is_record(repo, owner) else none
    if owner is not None and repo.is_exception(owner):
        family = none
    if _is_function_def(repo, binding):
        return _printed_definition(repo, binding, family)
    if family:
        return PrintedObject(None, none, family, none, frozenset(), none, frozenset(), none, frozenset())
    return None


def _printed_definition(
    repo: RepoClasses, binding: renamecheck.Binding, family: frozenset[renamecheck.Binding]
) -> PrintedObject:
    """What shows the name of a class or a def when printed."""
    definitions: set[renamecheck.Binding] = set()
    suspending: set[renamecheck.Binding] = set()
    expressions: set[ast.AST] = set()
    for node, scope in _nodes_inside(repo, binding):
        if isinstance(node, DEFINITIONS) and _is_shown_def(node):
            definitions.add(renamecheck.Binding(binding.module, scope, node.name))
            suspending.update({renamecheck.Binding(binding.module, scope, node.name)} if _suspends(node) else ())
        elif isinstance(node, (ast.Lambda, ast.GeneratorExp)):
            expressions.add(node)
        elif isinstance(node, ast.Name) and node.id == "__qualname__":
            around = renamecheck.Binding(binding.module, scope[:-1], scope[-1])
            expressions.update({node} if around in repo.nodes else ())
    nested = {b for b in definitions if b in repo.nodes and not repo.is_exception(b)}
    inside_family = frozenset(cls for b in nested for cls in repo.hierarchy(b))
    families = family | inside_family
    outer = [
        node
        for node, scope in _walk_scoped(repo.index[binding.module].tree)
        if isinstance(node, DEFINITIONS) and node.name == binding.name and scope == binding.scope
    ]
    owner = _owner_class(repo, binding)
    is_method = owner is not None and binding not in repo.nodes and any(_is_shown_def(node) for node in outer)
    return PrintedObject(
        binding,
        repo.hierarchy(owner) if owner is not None and is_method else frozenset(),
        family,
        frozenset(definitions),
        frozenset(expressions),
        inside_family,
        _methods(repo, families, _is_shown_def) | _standard_methods(repo, families),
        frozenset(suspending | ({binding} if any(_suspends(node) for node in outer) else set())),
        _methods(repo, families, _suspends),
    )


def _printed_at(repo: RepoClasses, binding: renamecheck.Binding, owner: renamecheck.Binding | None) -> str:
    """Where a value of the renamed class (or of the dataclass or NamedTuple whose field it is), the renamed function
    itself, or an object defined inside either, is printed, directly or through a name bound to it, as file:line;
    empty when nowhere. No map entry exempts it (the owner's strict decision: no carve-outs)."""
    printed = _printed_object(repo, binding, owner)
    return _first_printed_site(repo, printed) if printed is not None else ""


def _first_printed_site(repo: RepoClasses, printed: PrintedObject) -> str:
    """The first file:line, modules in name order, where a printed value shows the renamed object; empty when none."""
    for module in sorted(repo.index):
        refs = repo.refs[module]
        sites = sorted(
            (node.lineno, node.col_offset)
            for node in ast.walk(repo.index[module].tree)
            for value in _printed_values(refs, node)
            for where, part in _printed_parts(repo, module, value)
            if printed.shown_by(repo, where, part, _reads_name_alone(refs, node))
        )
        if sites:
            return f"{repo.index[module].path}:{sites[0][0]}"
    return ""


# Computed attribute lookups (NR-5).


def _pattern(expr: ast.expr) -> tuple[str, str]:
    """A non-literal name's literal prefix and suffix: "<prefix>" + <expr>, <expr> + "<suffix>", an f-string's leading
    and trailing constants; ("", "") matches every spelling."""
    parts: list[ast.expr] = []
    if isinstance(expr, ast.JoinedStr):
        parts = list(expr.values)
    elif isinstance(expr, ast.BinOp) and isinstance(expr.op, ast.Add):
        pending: list[ast.expr] = [expr]
        while pending:
            part = pending.pop(0)
            if isinstance(part, ast.BinOp) and isinstance(part.op, ast.Add):
                pending[:0] = [part.left, part.right]
            else:
                parts.append(part)
    if len(parts) < 2:
        return "", ""
    first, last = parts[0], parts[-1]
    prefix = first.value if _is_literal(first) else ""
    suffix = last.value if _is_literal(last) else ""
    return str(prefix), str(suffix)


def _is_literal(expr: ast.expr) -> bool:
    return isinstance(expr, ast.Constant) and isinstance(expr.value, str)


def _lookup_of(refs: References, call: ast.Call) -> tuple[ast.expr | None, ast.expr] | None:
    """A non-literal lookup's (receiver, name expression); patch.multiple's ** stands as an empty name (every
    spelling)."""
    func, args = call.func, call.args
    if _is_builtin(refs, func, LOOKUP_BUILTINS) and len(args) >= 2 and not _is_literal(args[1]):
        return args[0], args[1]
    if isinstance(func, ast.Attribute) and _spells(func.value, "patch") and args:
        names = [*args[1:2], *(k.value for k in call.keywords if k.arg == "attribute")]
        if func.attr == "object" and names and not _is_literal(names[0]):
            return args[0], names[0]
        if func.attr == "multiple" and any(k.arg is None for k in call.keywords):
            return args[0], ast.Name(id="")
    factory = func.attr if isinstance(func, ast.Attribute) else func.id if isinstance(func, ast.Name) else ""
    if factory in GETTER_FACTORIES:
        for part in args[:1] if factory == "methodcaller" else args:
            if not _is_literal(part):
                return None, part
    return None


def _lookups(repo: RepoClasses, module: renamecheck.PyModule) -> list[Lookup]:
    refs = repo.refs[module.module]
    found: list[Lookup] = []
    for node in ast.walk(module.tree):
        if isinstance(node, ast.Call) and (lookup := _lookup_of(refs, node)) is not None:
            receiver, name = lookup
            prefix, suffix = _pattern(name)
            found.append(Lookup(module.path, node.lineno, node.col_offset, module.module, prefix, suffix, receiver))
    return found


def _is_namespace(evidence: list[ast.expr]) -> bool:
    """A binding assigned from parse_args() or annotated as a Namespace."""
    return any(_spells(e, "parse_args") or _spells(e, "Namespace") for e in evidence)


def _reach(repo: RepoClasses, lookup: Lookup, family: frozenset[renamecheck.Binding]) -> str:
    """How a lookup's receiver relates to the classes: "family", "other" (a known other object) or "unknown"."""
    receiver = lookup.receiver
    if receiver is None:
        return "unknown"
    if isinstance(receiver, ast.Constant):
        return "other"
    target = repo.refs[lookup.module].get(receiver)
    if target is None:
        return "unknown"
    if isinstance(target, renamecheck.RepoModule):
        return "other"
    if isinstance(target, renamecheck.Unresolved):
        return "other" if target.kind in ("builtin", "external") else "unknown"
    if target in repo.nodes:
        return "family" if target in family else "other"
    if (cls := _receiver_class(repo, target)) is not None:
        return "family" if cls in family else "other"
    evidence = _type_evidence(repo, lookup.module).get(target, [])
    if any(_names_any(repo, lookup.module, e, family) for e in evidence):
        return "family"
    return "other" if _is_namespace(evidence) else "unknown"


def _member_lookup_at(repo: RepoClasses, lookups: list[Lookup], owner: renamecheck.Binding, old: str, new: str) -> str:
    family = repo.hierarchy(owner)
    for lookup in lookups:
        if not (lookup.matches(old) or lookup.matches(new)):
            continue
        reach = _reach(repo, lookup, family)
        if reach == "family" or (reach == "unknown" and _refers(repo, lookup.module, family)):
            return f"{lookup.path}:{lookup.line}"
    return ""


def _module_receiver(repo: RepoClasses, refs: References, expr: ast.expr | None) -> str:
    """The repo module an import binds the receiver to (a name, or a dotted attribute chain on one)."""
    if isinstance(expr, ast.Name):
        target = refs.get(expr)
        return target.module if isinstance(target, renamecheck.RepoModule) else ""
    if isinstance(expr, ast.Attribute):
        head = _module_receiver(repo, refs, expr.value)
        dotted = f"{head}.{expr.attr}"
        return dotted if head and dotted in repo.index else ""
    return ""


def _module_lookup_at(repo: RepoClasses, lookups: list[Lookup], binding: renamecheck.Binding, new: str) -> str:
    for lookup in lookups:
        if not (lookup.matches(binding.name) or lookup.matches(new)):
            continue
        if _module_receiver(repo, repo.refs[lookup.module], lookup.receiver) == binding.module:
            return f"{lookup.path}:{lookup.line}"
    return ""


# Hooks, dunders and argparse.


def _is_dunder(name: str) -> bool:
    return len(name) > 4 and name.startswith("__") and name.endswith("__")


def _class_name(cls: type) -> str:
    return cls.__qualname__ if cls.__module__ == "builtins" else f"{cls.__module__}.{cls.__qualname__}"


def _overridden(repo: RepoClasses, owner: renamecheck.Binding, old: str, new: str) -> str:
    """<base>.<name> for the first of old and new that a standard-library base in the MRO defines, or that is a
    dunder (object when no standard-library base defines it)."""
    mro: list[type] = []
    for base in repo.stdlib_of(owner):
        if isinstance(base, type):
            mro.extend(k for k in base.__mro__ if k not in mro)
    if object not in mro:
        mro.append(object)
    for name in (old, new):
        for cls in mro:
            if name in vars(cls):
                return f"{_class_name(cls)}.{name}"
        if _is_dunder(name):
            return f"object.{name}"
    return ""


def _argparse_dests(tree: ast.Module) -> set[str]:
    """Every dest an add_argument of the module declares: dest=, else the first long flag, else the first short flag
    or the positional name."""
    found: set[str] = set()
    for node in ast.walk(tree):
        if not (isinstance(node, ast.Call) and isinstance(node.func, ast.Attribute)):
            continue
        if node.func.attr != "add_argument":
            continue
        flags = [str(a.value) for a in node.args if _is_literal(a)]
        dest = [str(k.value.value) for k in node.keywords if k.arg == "dest" and _is_literal(k.value)]
        longs = [f for f in flags if f.startswith("--")]
        chosen = dest[0] if dest else longs[0] if longs else flags[0] if flags else ""
        if chosen:
            found.add(chosen.lstrip("-").replace("-", "_") if not dest else chosen)
    return found


def _argparse_dest(repo: RepoClasses, owner: renamecheck.Binding, old: str, new: str) -> str:
    family = repo.hierarchy(owner)
    dests: set[str] = set()
    for module in sorted(repo.index):
        if _refers(repo, module, family):
            dests |= _argparse_dests(repo.index[module].tree)
    return next((name for name in (old, new) if name in dests), "")


# Refused outright.


def _relative_source(module: renamecheck.PyModule, node: ast.ImportFrom) -> str:
    """The absolute module a from-import names: a relative one resolved against the module's package."""
    if not node.level:
        return node.module or ""
    package = module.module if module.path.endswith("__init__.py") else module.module.rpartition(".")[0]
    parts = package.split(".") if package else []
    if node.level - 1 > len(parts):
        return ""
    base = ".".join(parts[: len(parts) - (node.level - 1)])
    return ".".join(p for p in (base, node.module or "") if p)


def _imports_module(module: renamecheck.PyModule, node: ast.ImportFrom, target: str) -> bool:
    source = _relative_source(module, node)
    return source == target or any(f"{source}.{a.name}" == target for a in node.names)


def _refused_imports(
    repo: RepoClasses, binding: renamecheck.Binding, owner: renamecheck.Binding | None
) -> list[tuple[str, str, str]]:
    """(module, kind, file:line) for each module that refers to the renamed object (or from-imports its module) and
    has a star import, a relative import or a module __getattr__: its first such statement in source order."""
    family = repo.hierarchy(owner) if owner is not None else frozenset({binding})
    found: list[tuple[str, str, str]] = []
    for name in sorted(repo.index):
        module = repo.index[name]
        refers = _refers(repo, name, family)
        sites: list[tuple[int, str]] = []
        for node in ast.walk(module.tree):
            if isinstance(node, ast.ImportFrom) and (refers or _imports_module(module, node, binding.module)):
                kind = "relative import" if node.level else "star import" if node.names[0].name == "*" else ""
                sites.extend([(node.lineno, kind)] if kind else [])
        if refers:
            sites.extend(
                (node.lineno, "module __getattr__")
                for node in module.tree.body
                if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)) and node.name == "__getattr__"
            )
        if sites:
            line, kind = min(sites)
            found.append((name, kind, f"{module.path}:{line}"))
    return found
