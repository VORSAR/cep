"""The Python proof's refusals of a renamed class or function used as a value (D-VALUE) and of a name a module prints
(DQ-9, P-E7, P-E7b, P-PRINT3): through a read of __name__ or __qualname__, or an instance, a generator, a coroutine, a
bound method or an object defined inside the renamed one. Standard library only."""

import ast
import builtins
import collections
import dataclasses
from collections.abc import Callable, Iterator

from gate.bench import rename_escapes, rename_lookups, rename_scopes

PRINTING_BUILTINS = frozenset({"repr", "str", "print", "ascii", "format"})
CLASS_READERS = frozenset({"type", "vars"})
GETATTR_BUILTIN = frozenset({"getattr"})

# The names of the builtin classes that may type a value of a repo class; held as names, so the proof's own code
# holds no builtin class as a value (that is an unread run-time form, and would refuse every member rename).
OPEN_BUILTIN_CLASS_NAMES = frozenset({"object", "type", "super"})

# Objects used as a value (D-VALUE).


def value_reads(tree: ast.Module) -> list[ast.Name | ast.Attribute]:
    """Every name or dotted name a module reads as a value: not a call's callee, a class's base, a decorator, an
    annotation, an isinstance or issubclass class, an except type, a class pattern, nor the object before a dot;
    and what any := binds."""
    skipped: set[ast.AST] = set()
    for node in ast.walk(tree):
        if isinstance(node, ast.Call):
            skipped.add(node.func)
        elif isinstance(node, rename_lookups.DEFINITIONS):
            skipped.update(node.decorator_list)
            if isinstance(node, ast.ClassDef):
                skipped.update(base.value for base in node.bases if isinstance(base, ast.Subscript))
    reads = {node: None for node in rename_escapes._value_uses(tree) if node not in skipped}
    for node in ast.walk(tree):
        if isinstance(node, ast.NamedExpr) and isinstance(node.value, (ast.Name, ast.Attribute)):
            reads[node.value] = None
    return list(reads)


def value_sites(
    repo: rename_lookups.RepoClasses, binding: rename_scopes.Binding, owner: rename_scopes.Binding | None
) -> list[str]:
    """Where the renamed class or function is used as a value, as file:line, modules in name order: a read of its name,
    of a name a from-import binds to it, or of a method through a receiver that may be its class's."""
    nodes = [
        node
        for node, scope in rename_lookups._walk_scoped(repo.index[binding.module].tree)
        if isinstance(node, rename_lookups.DEFINITIONS) and node.name == binding.name and scope == binding.scope
    ]
    if binding.holder >= 0 or not nodes or all(_is_property(node) for node in nodes):
        return []
    owners = repo.hierarchy(owner) if owner is not None else frozenset()
    sites: list[str] = []
    for module in sorted(repo.index):
        lines = sorted(
            node.lineno
            for node in repo.value_reads[module]
            if _denotes(repo, module, node, binding) or _may_read_member(repo, module, node, binding, owners)
        )
        sites.extend(f"{repo.index[module].path}:{line}" for line in lines)
    return sites


def _denotes(repo: rename_lookups.RepoClasses, module: str, node: ast.expr, binding: rename_scopes.Binding) -> bool:
    """Whether a name denotes the binding, directly or through the from-imports that bind it."""
    target = repo.refs[module].get(node)
    followed: set[rename_scopes.Binding] = set()
    while isinstance(target, rename_scopes.Binding) and target not in followed:
        if target == binding:
            return True
        followed.add(target)
        imported = [repo.refs[m][e] for m, e in repo.bound_to.get(target, []) if m == rename_lookups.FROM_IMPORTS]
        target = imported[0] if imported else None
    return False


def _may_read_member(
    repo: rename_lookups.RepoClasses,
    module: str,
    node: ast.expr,
    binding: rename_scopes.Binding,
    owners: frozenset[rename_scopes.Binding],
) -> bool:
    """Whether x.<member> may read the renamed member of one of the classes: x can be one, or nothing types x."""
    if not owners or not isinstance(node, ast.Attribute) or node.attr != binding.name:
        return False
    if isinstance(repo.refs[module].get(node), rename_scopes.Binding):
        return False
    return any(
        rename_lookups._can_be(repo, m, receiver, owners) or not _is_known_other(repo, m, receiver)
        for m, receiver in rename_lookups._origins(repo, module, node.value)
    )


def _is_known_other(repo: rename_lookups.RepoClasses, module: str, receiver: ast.expr) -> bool:
    """Whether a receiver is no instance of a class judged: a literal, a module, an object outside the repo, a class, or
    a name typed only by builtin classes."""
    if isinstance(receiver, (ast.Constant, ast.JoinedStr)):
        return True
    refs = repo.refs[module]
    target = refs.get(receiver)
    if isinstance(target, rename_scopes.Unresolved):
        return target.kind in ("builtin", "external")
    if not isinstance(target, rename_scopes.Binding):
        return isinstance(target, rename_scopes.RepoModule)
    if target in repo.nodes or rename_lookups._receiver_class(repo, target) is not None:
        return True
    evidence = repo.typed_by.get(target, [])
    return bool(evidence) and all(_is_builtin_class(repo.refs[m], e) for m, e in evidence)


def _is_builtin_class(refs: rename_lookups.References, expr: ast.expr) -> bool:
    """A builtin class's name (str, int, list[int]) that types only values of its own."""
    if isinstance(expr, ast.Subscript):
        return False
    named = getattr(builtins, expr.id, None) if isinstance(expr, ast.Name) else None
    return (
        isinstance(named, type)
        and expr.id not in OPEN_BUILTIN_CLASS_NAMES
        and not isinstance(refs.get(expr), rename_scopes.Binding)
    )


# Names a module prints (DQ-9).


def _printed_values(refs: rename_lookups.References, node: ast.AST) -> list[ast.expr]:
    """The values a node formats into text: x.__name__ and getattr(x, "__name__") (each also with __qualname__),
    attrgetter("__class__.__name__")(x), repr/str/format/print(x), x.__repr__() (__str__, __format__), {x}, {x!r},
    '%r'/'%s' % x, '{}'.format(x), and a name __qualname__ (the class's own in its body)."""
    match node:
        case ast.Attribute(attr="__name__" | "__qualname__", value=value):
            return [value]
        case ast.Call(func=func, args=[value, ast.Constant(value="__name__" | "__qualname__"), *_]) if (
            rename_lookups._is_builtin(refs, func, GETATTR_BUILTIN)
        ):
            return [value]
        case ast.Name(id="__qualname__", ctx=ast.Load()):
            return [node]
        case ast.Call(func=func, args=args) if rename_lookups._is_builtin(refs, func, PRINTING_BUILTINS):
            return list(args)
        case ast.Call(func=ast.Attribute(attr="__repr__" | "__str__" | "__format__", value=value), args=args):
            return [value, *args]
        case ast.Call(func=ast.Call(func=func, args=names), args=args) if rename_lookups._spells(func, "attrgetter"):
            return list(args) if any(_reads_a_name(name) for name in names) else []
        case ast.Call(func=ast.Attribute(attr="format", value=ast.Constant(value=str())), args=args, keywords=kws):
            return [*args, *(k.value for k in kws)]
        case ast.FormattedValue(value=value):
            return [value]
        case ast.BinOp(op=ast.Mod(), left=ast.Constant(value=str()), right=right):
            return list(right.elts) if isinstance(right, ast.Tuple) else [right]
    return []


def _reads_a_name(name: ast.expr) -> bool:
    """Whether an attrgetter's literal name reads a class or a name on its way."""
    parts = str(name.value).split(".") if isinstance(name, ast.Constant) else []
    return not {"__class__", "__name__", "__qualname__"}.isdisjoint(parts)


def _reads_name_alone(refs: rename_lookups.References, node: ast.AST) -> bool:
    """Whether the node reads a value's __name__, which names no object around it."""
    match node:
        case ast.Attribute(attr="__name__"):
            return True
        case ast.Call(func=func, args=[_, ast.Constant(value="__name__"), *_]):
            return rename_lookups._is_builtin(refs, func, GETATTR_BUILTIN)
    return False


def _class_read_of(refs: rename_lookups.References, expr: ast.expr) -> ast.expr | None:
    """The x of type(x) and x.__class__, and of vars(x) and x.__dict__ (a class's dictionary shows its functions)."""
    match expr:
        case ast.Call(func=func, args=[instance]) if rename_lookups._is_builtin(refs, func, CLASS_READERS):
            return instance
        case ast.Attribute(attr="__class__" | "__dict__", value=instance):
            return instance
    return None


def _may_show_class(
    repo: rename_lookups.RepoClasses, module: str, value: ast.expr, families: frozenset[rename_scopes.Binding]
) -> bool:
    """Whether value, or the x of a class read of it (vars(type(x)) too), can be one of the classes or an instance."""
    pending = [(module, value)]
    followed: set[ast.expr] = set()
    while pending:
        where, part = pending.pop()
        if part in followed:
            continue
        followed.add(part)
        if rename_lookups._can_be(repo, where, part, families):
            return True
        if (instance := _class_read_of(repo.refs[where], part)) is not None:
            pending.extend(rename_lookups._origins(repo, where, instance))
    return False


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


def _printed_parts(repo: rename_lookups.RepoClasses, module: str, expr: ast.expr) -> list[tuple[str, ast.expr]]:
    """Every expression, with its module, whose value a print of expr may show: its origins, and each element of a
    display among them. What a starred expression spreads is followed, its value itself is not shown."""
    found: list[tuple[str, ast.expr]] = []
    pending = [(module, expr)]
    followed: set[tuple[ast.expr, bool]] = set()
    while pending:
        where, part = pending.pop(0)
        starred = isinstance(part, ast.Starred)
        for origin_module, origin in rename_lookups._origins(
            repo, where, part.value if isinstance(part, ast.Starred) else part
        ):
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


def _is_record(repo: rename_lookups.RepoClasses, cls: rename_scopes.Binding) -> bool:
    """A dataclass (any decorator spelled dataclass, called or not) or a NamedTuple subclass."""
    node = repo.nodes[cls]
    decorators = [d.func if isinstance(d, ast.Call) else d for d in node.decorator_list]
    return any(rename_lookups._spells(d, "dataclass") for d in decorators) or any(
        rename_lookups._spells(b, "NamedTuple") for b in node.bases
    )


def _is_function_def(repo: rename_lookups.RepoClasses, binding: rename_scopes.Binding) -> bool:
    """Whether the binding is a def statement's name (not a class, a parameter or an assigned name)."""
    return binding.holder < 0 and any(
        isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef))
        and node.name == binding.name
        and scope == binding.scope
        for node, scope in rename_lookups._walk_scoped(repo.index[binding.module].tree)
    )


def _is_property(node: ast.AST) -> bool:
    """A def read as a value, never printed as a function: a property, its setter or deleter, a cached_property."""
    return isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)) and any(
        rename_lookups._spells(decorator, spelling)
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
        if not isinstance(part, (*rename_lookups.DEFINITIONS, ast.Lambda)):
            pending.extend(ast.iter_child_nodes(part))
    return False


def _is_shown_def(node: ast.AST) -> bool:
    """A class or a def whose name a print of it shows: not a property, unless its value is a generator."""
    return isinstance(node, rename_lookups.DEFINITIONS) and (_suspends(node) or not _is_property(node))


def _nodes_inside(
    repo: rename_lookups.RepoClasses, binding: rename_scopes.Binding
) -> Iterator[tuple[ast.AST, tuple[str, ...]]]:
    """Every node inside the class or function the binding names, with its scope."""
    outer = (*binding.scope, binding.name)
    for node, scope in rename_lookups._walk_scoped(repo.index[binding.module].tree):
        if scope[: len(outer)] == outer:
            yield node, scope


def _methods(
    repo: rename_lookups.RepoClasses, family: frozenset[rename_scopes.Binding], chosen: Callable[[ast.AST], bool]
) -> frozenset[str]:
    """The names of the chosen defs the classes' bodies hold."""
    return frozenset(
        node.name
        for cls in family
        for node in repo.nodes[cls].body
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)) and chosen(node)
    )


def _standard_methods(repo: rename_lookups.RepoClasses, family: frozenset[rename_scopes.Binding]) -> frozenset[str]:
    """The methods the classes inherit from the standard library (object's, a NamedTuple's included), without the names
    a class body binds to data."""
    bases: list[type] = [object] if family else []
    bases.extend(b for cls in family for b in repo.stdlib_bases.get(cls, []) if isinstance(b, type))
    if any(rename_lookups._spells(base, "NamedTuple") for cls in family for base in repo.nodes[cls].bases):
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

    itself: rename_scopes.Binding | None
    owners: frozenset[rename_scopes.Binding]
    family: frozenset[rename_scopes.Binding]
    inside: frozenset[rename_scopes.Binding]
    expressions_inside: frozenset[ast.AST]
    inside_family: frozenset[rename_scopes.Binding]
    bound_methods: frozenset[str]
    suspending: frozenset[rename_scopes.Binding]
    suspending_methods: frozenset[str]

    def shown_by(self, repo: rename_lookups.RepoClasses, module: str, value: ast.expr, name_only: bool) -> bool:
        """Whether printing value (its __name__ alone when name_only) shows the renamed name."""
        families = self.family if name_only else self.family | self.inside_family
        if not name_only and value in self.expressions_inside:
            return True
        if _may_show_class(repo, module, value, families):
            return True
        if isinstance(value, ast.Call):
            callees = rename_lookups._origins(repo, module, value.func)
            return any(self._names(repo, m, c, name_only, self.suspending, self.suspending_methods) for m, c in callees)
        functions = self.inside if self.itself is None else self.inside | {self.itself}
        return self._names(repo, module, value, name_only, functions, self.bound_methods)

    def _names(
        self,
        repo: rename_lookups.RepoClasses,
        module: str,
        value: ast.expr,
        name_only: bool,
        functions: frozenset[rename_scopes.Binding],
        methods: frozenset[str],
    ) -> bool:
        """Whether value is one of the functions, or one of the methods of a value of the classes."""
        target = repo.refs[module].get(value)
        if target in functions:
            return not name_only or target == self.itself
        if self.itself in functions and _may_read_member(repo, module, value, self.itself, self.owners):
            return True
        if name_only or not isinstance(value, ast.Attribute) or value.attr not in methods:
            return False
        receiver = repo.refs[module].get(value.value)
        if receiver in repo.nodes and receiver != self.itself:
            return False
        families = self.family | self.inside_family
        return any(
            rename_lookups._can_be(repo, m, v, families) for m, v in rename_lookups._origins(repo, module, value.value)
        )


def _printed_object(
    repo: rename_lookups.RepoClasses, binding: rename_scopes.Binding, owner: rename_scopes.Binding | None
) -> PrintedObject | None:
    """What shows the binding's name when printed; None when nothing does."""
    none: frozenset[rename_scopes.Binding] = frozenset()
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
    repo: rename_lookups.RepoClasses, binding: rename_scopes.Binding, family: frozenset[rename_scopes.Binding]
) -> PrintedObject:
    """What shows the name of a class or a def when printed."""
    definitions: set[rename_scopes.Binding] = set()
    suspending: set[rename_scopes.Binding] = set()
    expressions: set[ast.AST] = set()
    for node, scope in _nodes_inside(repo, binding):
        if isinstance(node, rename_lookups.DEFINITIONS) and _is_shown_def(node):
            definitions.add(rename_scopes.Binding(binding.module, scope, node.name))
            suspending.update({rename_scopes.Binding(binding.module, scope, node.name)} if _suspends(node) else ())
        elif isinstance(node, (ast.Lambda, ast.GeneratorExp)):
            expressions.add(node)
        elif isinstance(node, ast.Name) and node.id == "__qualname__":
            around = rename_scopes.Binding(binding.module, scope[:-1], scope[-1])
            expressions.update({node} if around in repo.nodes else ())
    nested = {b for b in definitions if b in repo.nodes and not repo.is_exception(b)}
    inside_family = frozenset(cls for b in nested for cls in repo.hierarchy(b))
    families = family | inside_family
    outer = [
        node
        for node, scope in rename_lookups._walk_scoped(repo.index[binding.module].tree)
        if isinstance(node, rename_lookups.DEFINITIONS) and node.name == binding.name and scope == binding.scope
    ]
    owner = rename_lookups._owner_class(repo, binding)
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


def printed_at(
    repo: rename_lookups.RepoClasses, binding: rename_scopes.Binding, owner: rename_scopes.Binding | None
) -> str:
    """Where a value of the renamed class (or of the dataclass or NamedTuple whose field it is), the renamed function
    itself, or an object defined inside either, is printed, directly or through a name bound to it, as file:line;
    empty when nowhere. No map entry exempts it (the owner's strict decision: no carve-outs)."""
    printed = _printed_object(repo, binding, owner)
    return _first_printed_site(repo, printed) if printed is not None else ""


def _first_printed_site(repo: rename_lookups.RepoClasses, printed: PrintedObject) -> str:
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
