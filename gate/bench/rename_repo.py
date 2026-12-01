"""The Python proof's view of the repo (S1.1c-12 design note v4 §3.4, §3.5): every tracked module's references,
classes, external imports and calls computed once per proof (Repo), the class index and receiver walk the lookups and
printed-name rules share (RepoClasses), and the helpers that read them. Imports the standard library and
gate.bench's rename_scopes only."""

import ast
import builtins
import dataclasses
import functools
import importlib
import symtable
import sys
import warnings
from collections.abc import Iterator

from gate.bench import rename_scopes

# The callables that build a type from names given as data: the argument holding the names (its position, and its
# keyword when it has one), and what each name becomes.
TYPE_BUILDERS = {
    "Enum": (1, "names", "member"),
    "Flag": (1, "names", "member"),
    "IntEnum": (1, "names", "member"),
    "IntFlag": (1, "names", "member"),
    "NamedTuple": (1, "fields", "field"),
    "ReprEnum": (1, "names", "member"),
    "StrEnum": (1, "names", "member"),
    "namedtuple": (1, "field_names", "field"),
    "type": (2, None, "attribute"),
}


@dataclasses.dataclass(frozen=True)
class Site:
    """One place in a module: its repo-relative path and line."""

    path: str
    line: int


class Repo:
    """Every tracked module's references, classes, external imports and calls, computed once per proof."""

    def __init__(self, index: dict[str, rename_scopes.PyModule]) -> None:
        self.index = index
        self.hierarchy = rename_scopes.Hierarchy(index)
        self.references = {m: rename_scopes.references(index, m, self.hierarchy) for m in sorted(index)}
        self.classes = self._classes()
        self.imports = {m: external_imports(index, index[m].tree) for m in sorted(index)}
        self.calls = {m: [n for n in ast.walk(index[m].tree) if isinstance(n, ast.Call)] for m in sorted(index)}
        self.callees = {id(c.func) for calls in self.calls.values() for c in calls}
        self.unresolved = {r.spelling for refs in self.references.values() for r in refs.values() if is_open(r)}

    def _classes(self) -> list[rename_scopes.Binding]:
        """Every class statement of every module, at any depth, sorted."""
        found: list[rename_scopes.Binding] = []
        for module in sorted(self.index):
            pending: list[tuple[tuple[str, ...], list[ast.stmt]]] = [((), self.index[module].tree.body)]
            while pending:
                path, body = pending.pop()
                for statement in body:
                    if isinstance(statement, (ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)):
                        if isinstance(statement, ast.ClassDef):
                            found.append(rename_scopes.Binding(module, path, statement.name))
                        pending.append(((*path, statement.name), statement.body))
        return sorted(set(found))

    def site(self, module: str, node: ast.expr) -> Site:
        return Site(self.index[module].path, node.lineno)

    @functools.cached_property
    def untyped_attributes(self) -> dict[str, Site]:
        """Each spelling of an attribute whose receiver the proof cannot type (?.attr), with its first site in sorted
        (path, line) order."""
        first: dict[str, Site] = {}
        for module in sorted(self.index):
            for node, reference in self.references[module].items():
                if not is_open(reference):
                    continue
                site = self.site(module, node)
                spelling = reference.spelling
                if spelling not in first or (site.path, site.line) < (first[spelling].path, first[spelling].line):
                    first[spelling] = site
        return first

    def subclasses(self, cls: rename_scopes.Binding) -> list[rename_scopes.Binding]:
        return [c for c in self.classes if c != cls and cls in self.hierarchy.mro(c)]

    def class_owners(self, spelling: str) -> list[rename_scopes.Binding]:
        """Every repo class that defines the spelling (a def, a class-body assignment or annotation, an instance
        attribute)."""
        return [c for c in self.classes if self.hierarchy.defines(c, spelling)]

    def outside_owners(self, spelling: str, other: str) -> list[str]:
        """A repo module-level name of the spelling when an unresolved ?.<spelling> or ?.<other> could reach it, then
        every builtin type and every class of an imported standard-library module with that attribute."""
        owners: list[str] = []
        if spelling in self.unresolved or other in self.unresolved:
            owners += [
                f"{m}:{spelling}"
                for m in sorted(self.index)
                if rename_scopes.resolve_scope_path(self.index[m], (spelling,)) is not None
            ]
        owners += sorted(
            f"builtins.{name}.{spelling}"
            for name, kind in vars(builtins).items()
            if isinstance(kind, type) and spelling in dir(kind)
        )
        imported = {n for imports in self.imports.values() for n in imports.values()}
        for name in sorted(imported | {n.rpartition(".")[0] for n in imported} - {""}):
            module = stdlib_module(name)
            if module is None:
                continue
            owners += sorted(
                f"{name}.{class_name}.{spelling}"
                for class_name, kind in vars(module).items()
                if isinstance(kind, type) and spelling in dir(kind)
            )
        return owners

    def unresolved_base(self, cls: rename_scopes.Binding) -> tuple[ast.expr, Site] | None:
        """The class's first base that is neither a repo class (through re-exports) nor a builtin or standard-library
        class: an unresolved name, a computed base, a call."""
        node = self.hierarchy.node(cls)
        for base in node.bases if node is not None else []:
            if self.hierarchy.base_class(cls.module, base) is None and not self._is_outside_class(cls.module, base):
                return base, self.site(cls.module, base)
        return None

    def _is_outside_class(self, module: str, base: ast.expr) -> bool:
        """A builtins type the module does not rebind, or a class (or a base form such as typing.NamedTuple) of a
        standard-library module the module imports."""
        root = self.references[module].get(attribute_root(base))
        if not isinstance(root, rename_scopes.Unresolved) or root.kind not in rename_scopes.OUTSIDE_KINDS:
            return False
        if root.kind == "builtin":
            return isinstance(base, ast.Name) and isinstance(getattr(builtins, base.id, None), type)
        qualified = qualified_name(base, self.imports[module])
        parent, _, name = (qualified or "").rpartition(".")
        found = getattr(stdlib_module(parent), name, None) if parent else None
        return isinstance(found, type) or hasattr(found, "__mro_entries__")


def is_open(reference: rename_scopes.Reference | None) -> bool:
    """An unresolved attribute, ?.attr."""
    return isinstance(reference, rename_scopes.Unresolved) and reference.kind == "attribute"


def external_imports(index: dict[str, rename_scopes.PyModule], tree: ast.Module) -> dict[str, str]:
    """Each name an import of a module outside the repo binds, anywhere in the module, mapped to its dotted target."""
    bound: dict[str, str] = {}
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            for alias in node.names:
                if rename_scopes.is_repo_module(index, alias.name):
                    continue
                top = alias.name.partition(".")[0]
                bound[alias.asname or top] = alias.name if alias.asname else top
        elif isinstance(node, ast.ImportFrom) and node.module and not node.level:
            if rename_scopes.is_repo_module(index, node.module):
                continue
            for alias in node.names:
                if alias.name != "*":
                    bound[alias.asname or alias.name] = f"{node.module}.{alias.name}"
    return bound


def stdlib_module(name: str) -> object | None:
    """The standard-library module a dotted import names (a module, or a module's attribute that is a module); None
    for anything else."""
    if not rename_scopes.importable_stdlib(name):
        return None
    with warnings.catch_warnings():
        warnings.simplefilter("ignore")
        try:
            return importlib.import_module(name)
        except ImportError:
            parent, _, attribute = name.rpartition(".")
            if not parent:
                return None
            found = getattr(stdlib_module(parent), attribute, None)
            return found if isinstance(found, type(sys)) else None


def qualified_name(node: ast.expr, imports: dict[str, str]) -> str | None:
    """The dotted name an expression denotes through the module's external imports, or None."""
    if isinstance(node, ast.Name):
        return imports.get(node.id)
    if isinstance(node, ast.Attribute):
        base = qualified_name(node.value, imports)
        return f"{base}.{node.attr}" if base else None
    return None


def attribute_root(node: ast.expr) -> ast.expr:
    while isinstance(node, ast.Attribute):
        node = node.value
    return node


def owner_class(member: rename_scopes.Binding) -> rename_scopes.Binding:
    """The class a member binding (scope the class's path) belongs to."""
    return rename_scopes.Binding(member.module, member.scope[:-1], member.scope[-1])


def is_repo_callable(repo: Repo, reference: rename_scopes.Reference | None) -> bool:
    """A repo class, or a repo def (a function or method)."""
    if not isinstance(reference, rename_scopes.Binding) or reference.holder >= 0 or reference.module not in repo.index:
        return False
    if repo.hierarchy.is_class(reference):
        return True
    table = rename_scopes.symbol_table_at(repo.index[reference.module].table, (*reference.scope, reference.name))
    return table is not None and table.get_type() == symtable.SymbolTableType.FUNCTION


def names_argument(call: ast.Call, builder: str) -> ast.expr | None:
    """The argument of a TYPE_BUILDERS call that holds the names, or None."""
    position, keyword, _ = TYPE_BUILDERS[builder]
    if len(call.args) > position:
        return call.args[position]
    return next((k.value for k in call.keywords if keyword is not None and k.arg == keyword), None)


DEFINITIONS = (ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)

# The references of the expressions that stand for what a from-import binds (RepoClasses.bound_to); no module's name.
FROM_IMPORTS = ""

type References = dict[ast.expr, rename_scopes.Reference]


@dataclasses.dataclass
class RepoClasses:
    """Every class of the index with its repo bases, its standard-library bases and its count of bases neither
    resolves, every module's references, the expressions that type each binding and those it is bound to (each with
    the module it stands in), and every module's reads of a name as a value."""

    index: dict[str, rename_scopes.PyModule]
    refs: dict[str, References]
    nodes: dict[rename_scopes.Binding, ast.ClassDef]
    repo_bases: dict[rename_scopes.Binding, list[rename_scopes.Binding]]
    stdlib_bases: dict[rename_scopes.Binding, list[object]]
    unresolved_bases: dict[rename_scopes.Binding, int]
    typed_by: dict[rename_scopes.Binding, list[tuple[str, ast.expr]]] = dataclasses.field(default_factory=dict)
    bound_to: dict[rename_scopes.Binding, list[tuple[str, ast.expr]]] = dataclasses.field(default_factory=dict)
    value_reads: dict[str, list[ast.Name | ast.Attribute]] = dataclasses.field(default_factory=dict)

    def ancestors(self, cls: rename_scopes.Binding) -> list[rename_scopes.Binding]:
        found: list[rename_scopes.Binding] = []
        pending = list(self.repo_bases.get(cls, []))
        while pending:
            base = pending.pop(0)
            if base not in found and base != cls:
                found.append(base)
                pending.extend(self.repo_bases.get(base, []))
        return found

    def hierarchy(self, cls: rename_scopes.Binding) -> frozenset[rename_scopes.Binding]:
        """The class, its repo bases and its repo subclasses."""
        subclasses = {other for other in self.nodes if cls in self.ancestors(other)}
        return frozenset({cls, *self.ancestors(cls), *subclasses})

    def stdlib_of(self, cls: rename_scopes.Binding) -> list[object]:
        """The standard-library bases of the class and of its repo bases."""
        return [b for c in (cls, *self.ancestors(cls)) for b in self.stdlib_bases.get(c, [])]

    def is_exception(self, cls: rename_scopes.Binding) -> bool:
        """A class deriving from BaseException, or with a base neither the repo nor the standard library resolves."""
        if any(self.unresolved_bases.get(c, 0) for c in (cls, *self.ancestors(cls))):
            return True
        return any(isinstance(b, type) and issubclass(b, BaseException) for b in self.stdlib_of(cls))


def walk_scoped(tree: ast.AST) -> Iterator[tuple[ast.AST, tuple[str, ...]]]:
    """Every node of tree with the path of the defs and classes around it, in source order."""
    stack: list[tuple[ast.AST, tuple[str, ...]]] = [(tree, ())]
    while stack:
        node, scope = stack.pop()
        yield node, scope
        inner = (*scope, node.name) if isinstance(node, DEFINITIONS) else scope
        stack.extend((child, inner) for child in reversed(list(ast.iter_child_nodes(node))))


def possible_values(expr: ast.expr) -> list[ast.expr]:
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
    return [value for part in parts for value in possible_values(part)]


def origins(repo: RepoClasses, module: str, expr: ast.expr) -> list[tuple[str, ast.expr]]:
    """Every expression, with its module, whose value expr may have, through the names bound to one another. A name
    bound more than once has every value it is ever bound to (stricter: the order of the bindings is not judged)."""
    found: list[tuple[str, ast.expr]] = []
    pending = [(module, value) for value in possible_values(expr)]
    followed: set[rename_scopes.Binding] = set()
    while pending:
        where, value = pending.pop(0)
        found.append((where, value))
        target = repo.refs[where].get(value)
        if isinstance(target, rename_scopes.Binding) and target not in followed:
            followed.add(target)
            pending.extend(repo.bound_to.get(target, []))
    return found


def repo_owner_class(repo: RepoClasses, binding: rename_scopes.Binding) -> rename_scopes.Binding | None:
    """The class whose member the binding is; None for a module-level name, a nested def or a local."""
    if binding.holder >= 0 or not binding.scope:
        return None
    owner = rename_scopes.Binding(binding.module, binding.scope[:-1], binding.scope[-1])
    return owner if owner in repo.nodes else None


def names_any(repo: RepoClasses, module: str, expr: ast.expr, family: frozenset[rename_scopes.Binding]) -> bool:
    """Whether the expression names one of the classes anywhere, directly or through a name bound to it."""
    pending = [(module, expr)]
    followed: set[ast.expr] = set()
    while pending:
        where, whole = pending.pop()
        for part in (part for part in ast.walk(whole) if isinstance(part, ast.expr) and part not in followed):
            followed.add(part)
            for origin_module, origin in origins(repo, where, part):
                if repo.refs[origin_module].get(origin) in family:
                    return True
                pending.append((origin_module, origin))
    return False


def receiver_class(repo: RepoClasses, binding: rename_scopes.Binding) -> rename_scopes.Binding | None:
    """The class whose method's first parameter (self or cls) the binding is."""
    if binding.holder != 0 or len(binding.scope) < 2:
        return None
    owner = rename_scopes.Binding(binding.module, binding.scope[:-2], binding.scope[-2])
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


def can_be(repo: RepoClasses, module: str, expr: ast.expr, family: frozenset[rename_scopes.Binding]) -> bool:
    """Whether the value of expr can be one of the classes, or an instance of one."""
    if isinstance(expr, ast.Call):
        return any(repo.refs[m].get(callee) in family for m, callee in origins(repo, module, expr.func))
    target = repo.refs[module].get(expr)
    if not isinstance(target, rename_scopes.Binding):
        return False
    if target in family or receiver_class(repo, target) in family:
        return True
    return any(names_any(repo, where, e, family) for where, e in repo.typed_by.get(target, []))


def is_builtin(refs: References, func: ast.expr, names: frozenset[str]) -> bool:
    return isinstance(func, ast.Name) and func.id in names and not isinstance(refs.get(func), rename_scopes.Binding)


def spells(expr: ast.expr, name: str) -> bool:
    return (isinstance(expr, ast.Name) and expr.id == name) or (isinstance(expr, ast.Attribute) and expr.attr == name)
