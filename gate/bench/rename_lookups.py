"""The Python proof's lookup refusals (design note §3.6): exception classes (the owner's strict rule), printed names
(DQ-9), objects used as a value (D-VALUE), computed attribute lookups (NR-5) and a top-level name looked up on its
module, hooks and dunders, argparse dests, and a star import, relative import or module __getattr__ in a module that
refers to a renamed object."""

import ast
import builtins
import dataclasses
import importlib
from collections.abc import Iterator

from gate.bench import rename_map, rename_printed, rename_scopes

LOOKUP_BUILTINS = frozenset({"getattr", "setattr", "hasattr", "delattr"})
GETTER_FACTORIES = frozenset({"attrgetter", "methodcaller"})

# The names that denote the class around a method (the second one called).
OWN_CLASS_NAMES = frozenset({"__class__", "super"})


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


def lookup_refusals(
    index: dict[str, rename_scopes.PyModule],
    rmap: rename_map.RenameMap,
    resolved: list[tuple[int, rename_scopes.Binding]],
) -> list[str]:
    """The §3.6 refusals of every resolved py[] entry, in entry order: exception class, printed name or value use,
    computed lookup (member, then module), hook or dunder, argparse dest, refused import."""
    repo = _repo_classes(index)
    lookups = sorted(lookup for name in sorted(index) for lookup in _lookups(repo, index[name]))
    refused: list[str] = []
    for i, binding in resolved:
        entry = rmap.py[i]
        key = f"{entry.module}:{entry.object}"
        old, new = binding.name, entry.to
        owner = rename_printed._owner_class(repo, binding)
        if binding.holder < 0 and binding in repo.nodes and repo.is_exception(binding):
            refused.append(f"py[{i}]: {key} is an exception class; exception classes are not renamed this sprint")
        elif printed := rename_printed.printed_at(repo, binding, owner):
            refused.append(f"py[{i}]: {key}: its name is printed at {printed}")
        elif used := rename_printed.value_sites(repo, binding, owner):
            refused.append(f"py[{i}]: {key}: used as a value at {used[0]}; its name may be printed")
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


def _import_aliases(module: rename_scopes.PyModule) -> dict[str, str]:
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
    if not dotted or not rename_scopes.importable_stdlib(dotted):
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


def _repo_classes(index: dict[str, rename_scopes.PyModule]) -> rename_printed.RepoClasses:
    refs = {name: rename_scopes.references(index, name) for name in sorted(index)}
    repo = rename_printed.RepoClasses(index, refs, {}, {}, {}, {})
    for name in sorted(index):
        for node, scope in rename_printed._walk_scoped(index[name].tree):
            if isinstance(node, ast.ClassDef):
                repo.nodes[rename_scopes.Binding(name, scope, node.name)] = node
    for name in sorted(index):
        refs[name].update(_own_class_reads(repo, name))
    for cls, node in sorted(repo.nodes.items()):
        aliases = _import_aliases(index[cls.module])
        for base in node.bases:
            target = refs[cls.module].get(base.value if isinstance(base, ast.Subscript) else base)
            if isinstance(target, rename_scopes.Binding) and target in repo.nodes:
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
                if isinstance(bound, rename_scopes.Binding):
                    repo.bound_to.setdefault(bound, []).extend(
                        (name, v) for v in rename_printed._possible_values(value)
                    )
        repo.value_reads[name] = rename_printed.value_reads(index[name].tree)
    refs[rename_printed.FROM_IMPORTS] = {}
    for name in sorted(index):
        for bound, imported in _module_names_imported(index[name]):
            stand_in = ast.Name(id=imported.name)
            refs[rename_printed.FROM_IMPORTS][stand_in] = imported
            repo.bound_to.setdefault(bound, []).append((rename_printed.FROM_IMPORTS, stand_in))
    return repo


def _own_class_reads(repo: rename_printed.RepoClasses, module: str) -> dict[ast.expr, rename_scopes.Reference]:
    """Each __class__ in a method of the module, and each super (a call of it gives a value that stands for self), with
    the class around it."""
    found: dict[ast.expr, rename_scopes.Reference] = {}
    for node, scope in rename_printed._walk_scoped(repo.index[module].tree):
        if not isinstance(node, ast.Name) or isinstance(repo.refs[module].get(node), rename_scopes.Binding):
            continue
        around = [rename_scopes.Binding(module, scope[:i], scope[i]) for i in range(len(scope) - 1)]
        classes = [cls for cls in around if cls in repo.nodes]
        if node.id in OWN_CLASS_NAMES and classes:
            found[node] = classes[-1]
    return found


def _module_names_imported(
    module: rename_scopes.PyModule,
) -> Iterator[tuple[rename_scopes.Binding, rename_scopes.Binding]]:
    """Each module-level name a from-import of the module binds (in a try or an if too), with the name it imports."""
    for node, scope in rename_printed._walk_scoped(module.tree):
        if isinstance(node, ast.ImportFrom) and scope == ():
            source = _relative_source(module, node)
            for alias in node.names:
                bound = rename_scopes.Binding(module.module, (), alias.asname or alias.name)
                yield bound, rename_scopes.Binding(source, (), alias.name)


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


def _refers(repo: rename_printed.RepoClasses, module: str, family: frozenset[rename_scopes.Binding]) -> bool:
    """Whether the module defines or names one of the bindings."""
    if any(b.module == module for b in family):
        return True
    return any(ref in family for ref in repo.refs[module].values())


# What a value may be.


def _type_evidence(repo: rename_printed.RepoClasses, module: str) -> dict[rename_scopes.Binding, list[ast.expr]]:
    """Each binding of the module with the expressions that type it: a parameter's or a name's annotation, the callee
    of a call assigned to it (directly or by with … as), and an except clause's type."""
    refs = repo.refs[module]
    evidence: dict[rename_scopes.Binding, list[ast.expr]] = {}
    for node, scope in rename_printed._walk_scoped(repo.index[module].tree):
        pairs: list[tuple[rename_scopes.Reference | None, ast.expr | None]] = []
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            arguments = [*node.args.posonlyargs, *node.args.args, *node.args.kwonlyargs]
            function = (*scope, node.name)
            pairs = [(rename_scopes.Binding(module, function, a.arg, 0), a.annotation) for a in arguments]
        elif isinstance(node, ast.AnnAssign):
            pairs = [(refs.get(node.target), node.annotation)]
        elif isinstance(node, ast.Assign) and isinstance(node.value, ast.Call):
            pairs = [(refs.get(t), node.value.func) for t in node.targets]
        elif isinstance(node, ast.withitem) and isinstance(node.context_expr, ast.Call) and node.optional_vars:
            pairs = [(refs.get(node.optional_vars), node.context_expr.func)]
        elif isinstance(node, ast.ExceptHandler) and node.name:
            pairs = [(rename_scopes.Binding(module, scope, node.name, 0 if scope else -1), node.type)]
        for target, expr in pairs:
            if isinstance(target, rename_scopes.Binding) and expr is not None:
                evidence.setdefault(target, []).append(expr)
    return evidence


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


def _lookup_of(refs: rename_printed.References, call: ast.Call) -> tuple[ast.expr | None, ast.expr] | None:
    """A non-literal lookup's (receiver, name expression); patch.multiple's ** stands as an empty name (every
    spelling)."""
    func, args = call.func, call.args
    if rename_printed._is_builtin(refs, func, LOOKUP_BUILTINS) and len(args) >= 2 and not _is_literal(args[1]):
        return args[0], args[1]
    if isinstance(func, ast.Attribute) and rename_printed._spells(func.value, "patch") and args:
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


def _lookups(repo: rename_printed.RepoClasses, module: rename_scopes.PyModule) -> list[Lookup]:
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
    return any(rename_printed._spells(e, "parse_args") or rename_printed._spells(e, "Namespace") for e in evidence)


def _reach(repo: rename_printed.RepoClasses, lookup: Lookup, family: frozenset[rename_scopes.Binding]) -> str:
    """How a lookup's receiver relates to the classes: "family", "other" (a known other object) or "unknown"."""
    receiver = lookup.receiver
    if receiver is None:
        return "unknown"
    if isinstance(receiver, ast.Constant):
        return "other"
    target = repo.refs[lookup.module].get(receiver)
    if target is None:
        return "unknown"
    if isinstance(target, rename_scopes.RepoModule):
        return "other"
    if isinstance(target, rename_scopes.Unresolved):
        return "other" if target.kind in ("builtin", "external") else "unknown"
    if target in repo.nodes:
        return "family" if target in family else "other"
    if (cls := rename_printed._receiver_class(repo, target)) is not None:
        return "family" if cls in family else "other"
    evidence = _type_evidence(repo, lookup.module).get(target, [])
    if any(rename_printed._names_any(repo, lookup.module, e, family) for e in evidence):
        return "family"
    return "other" if _is_namespace(evidence) else "unknown"


def _member_lookup_at(
    repo: rename_printed.RepoClasses, lookups: list[Lookup], owner: rename_scopes.Binding, old: str, new: str
) -> str:
    family = repo.hierarchy(owner)
    for lookup in lookups:
        if not (lookup.matches(old) or lookup.matches(new)):
            continue
        reach = _reach(repo, lookup, family)
        if reach == "family" or (reach == "unknown" and _refers(repo, lookup.module, family)):
            return f"{lookup.path}:{lookup.line}"
    return ""


def _module_receiver(repo: rename_printed.RepoClasses, refs: rename_printed.References, expr: ast.expr | None) -> str:
    """The repo module an import binds the receiver to (a name, or a dotted attribute chain on one)."""
    if isinstance(expr, ast.Name):
        target = refs.get(expr)
        return target.module if isinstance(target, rename_scopes.RepoModule) else ""
    if isinstance(expr, ast.Attribute):
        head = _module_receiver(repo, refs, expr.value)
        dotted = f"{head}.{expr.attr}"
        return dotted if head and dotted in repo.index else ""
    return ""


def _module_lookup_at(
    repo: rename_printed.RepoClasses, lookups: list[Lookup], binding: rename_scopes.Binding, new: str
) -> str:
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


def _overridden(repo: rename_printed.RepoClasses, owner: rename_scopes.Binding, old: str, new: str) -> str:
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


def argparse_cli_strings(tree: ast.Module) -> list[ast.Constant]:
    """Every string of the module's command lines (design note §3.6 argparse): each add_argument's flag or positional
    name, its dest= and each string of its choices= (a literal tuple, list or set, or one string)."""
    found: list[ast.Constant] = []
    for node in ast.walk(tree):
        if not (isinstance(node, ast.Call) and isinstance(node.func, ast.Attribute)):
            continue
        if node.func.attr != "add_argument":
            continue
        found.extend(a for a in node.args if isinstance(a, ast.Constant) and _is_literal(a))
        for keyword in node.keywords:
            choices = (
                keyword.value.elts if isinstance(keyword.value, ast.Tuple | ast.List | ast.Set) else [keyword.value]
            )
            if keyword.arg == "dest" or keyword.arg == "choices":
                found.extend(c for c in choices if isinstance(c, ast.Constant) and _is_literal(c))
    return found


def _argparse_dest(repo: rename_printed.RepoClasses, owner: rename_scopes.Binding, old: str, new: str) -> str:
    family = repo.hierarchy(owner)
    dests: set[str] = set()
    for module in sorted(repo.index):
        if _refers(repo, module, family):
            dests |= _argparse_dests(repo.index[module].tree)
    return next((name for name in (old, new) if name in dests), "")


# Refused outright.


def _relative_source(module: rename_scopes.PyModule, node: ast.ImportFrom) -> str:
    """The absolute module a from-import names: a relative one resolved against the module's package."""
    if not node.level:
        return node.module or ""
    package = module.module if module.path.endswith("__init__.py") else module.module.rpartition(".")[0]
    parts = package.split(".") if package else []
    if node.level - 1 > len(parts):
        return ""
    base = ".".join(parts[: len(parts) - (node.level - 1)])
    return ".".join(p for p in (base, node.module or "") if p)


def _imports_module(module: rename_scopes.PyModule, node: ast.ImportFrom, target: str) -> bool:
    source = _relative_source(module, node)
    return source == target or any(f"{source}.{a.name}" == target for a in node.names)


def _refused_imports(
    repo: rename_printed.RepoClasses, binding: rename_scopes.Binding, owner: rename_scopes.Binding | None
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
