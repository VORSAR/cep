"""The Python proof's escapes (S1.1c-12 design note v4 §3.5, P-PARAM and P-FORMS): a parameter rename refused where
its function, bound method or class can be called through a value no name types, and a member rename refused while the
tree builds attributes or members at run time in a form the proof cannot read. Standard library only."""

import ast
import builtins
import dataclasses
import enum
import functools
import importlib
import symtable
import sys
import warnings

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
class _Site:
    """One place in a module: its repo-relative path and line."""

    path: str
    line: int


class _Repo:
    """Every tracked module's references, classes, external imports and calls, computed once per proof."""

    def __init__(self, index: dict[str, rename_scopes.PyModule]) -> None:
        self.index = index
        self.hierarchy = rename_scopes.Hierarchy(index)
        self.references = {m: rename_scopes.references(index, m, self.hierarchy) for m in sorted(index)}
        self.classes = self._classes()
        self.imports = {m: _external_imports(index, index[m].tree) for m in sorted(index)}
        self.calls = {m: [n for n in ast.walk(index[m].tree) if isinstance(n, ast.Call)] for m in sorted(index)}
        self.callees = {id(c.func) for calls in self.calls.values() for c in calls}
        self.unresolved = {r.spelling for refs in self.references.values() for r in refs.values() if _is_open(r)}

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

    def site(self, module: str, node: ast.expr) -> _Site:
        return _Site(self.index[module].path, node.lineno)

    @functools.cached_property
    def untyped_attributes(self) -> dict[str, _Site]:
        """Each spelling of an attribute whose receiver the proof cannot type (?.attr), with its first site in sorted
        (path, line) order."""
        first: dict[str, _Site] = {}
        for module in sorted(self.index):
            for node, reference in self.references[module].items():
                if not _is_open(reference):
                    continue
                site = self.site(module, node)
                spelling = reference.spelling
                if spelling not in first or (site.path, site.line) < (first[spelling].path, first[spelling].line):
                    first[spelling] = site
        return first

    @functools.cached_property
    def unread_forms(self) -> list[tuple[str, _Site]]:
        """P-FORMS: every call that builds members at run time in a form the proof does not read."""
        return unread_forms(self)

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
            module = _stdlib_module(name)
            if module is None:
                continue
            owners += sorted(
                f"{name}.{class_name}.{spelling}"
                for class_name, kind in vars(module).items()
                if isinstance(kind, type) and spelling in dir(kind)
            )
        return owners

    def unresolved_base(self, cls: rename_scopes.Binding) -> tuple[ast.expr, _Site] | None:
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
        root = self.references[module].get(_root(base))
        if not isinstance(root, rename_scopes.Unresolved) or root.kind not in rename_scopes.OUTSIDE_KINDS:
            return False
        if root.kind == "builtin":
            return isinstance(base, ast.Name) and isinstance(getattr(builtins, base.id, None), type)
        qualified = _qualified(base, self.imports[module])
        parent, _, name = (qualified or "").rpartition(".")
        found = getattr(_stdlib_module(parent), name, None) if parent else None
        return isinstance(found, type) or hasattr(found, "__mro_entries__")


def _is_open(reference: rename_scopes.Reference | None) -> bool:
    """An unresolved attribute, ?.attr."""
    return isinstance(reference, rename_scopes.Unresolved) and reference.kind == "attribute"


def _external_imports(index: dict[str, rename_scopes.PyModule], tree: ast.Module) -> dict[str, str]:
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


def _stdlib_module(name: str) -> object | None:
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
            found = getattr(_stdlib_module(parent), attribute, None)
            return found if isinstance(found, type(sys)) else None


def _qualified(node: ast.expr, imports: dict[str, str]) -> str | None:
    """The dotted name an expression denotes through the module's external imports, or None."""
    if isinstance(node, ast.Name):
        return imports.get(node.id)
    if isinstance(node, ast.Attribute):
        base = _qualified(node.value, imports)
        return f"{base}.{node.attr}" if base else None
    return None


def _root(node: ast.expr) -> ast.expr:
    while isinstance(node, ast.Attribute):
        node = node.value
    return node


def _owner_class(member: rename_scopes.Binding) -> rename_scopes.Binding:
    """The class a member binding (scope the class's path) belongs to."""
    return rename_scopes.Binding(member.module, member.scope[:-1], member.scope[-1])


def _is_repo_callable(repo: _Repo, reference: rename_scopes.Reference | None) -> bool:
    """A repo class, or a repo def (a function or method)."""
    if not isinstance(reference, rename_scopes.Binding) or reference.holder >= 0 or reference.module not in repo.index:
        return False
    if repo.hierarchy.is_class(reference):
        return True
    table = rename_scopes.symbol_table_at(repo.index[reference.module].table, (*reference.scope, reference.name))
    return table is not None and table.get_type() == symtable.SymbolTableType.FUNCTION


def _names_argument(call: ast.Call, builder: str) -> ast.expr | None:
    """The argument of a TYPE_BUILDERS call that holds the names, or None."""
    position, keyword, _ = TYPE_BUILDERS[builder]
    if len(call.args) > position:
        return call.args[position]
    return next((k.value for k in call.keywords if keyword is not None and k.arg == keyword), None)


# The builtin decorators that leave a function's keywords and its callers as they are.
TYPED_DECORATORS = ("classmethod", "staticmethod")

# The functions that build a class whose names no rule reads. Each function here is spelled as a string: a tracked
# module that names one as a value is itself an unread form.
UNREAD_BUILDERS = ("dataclasses.make_dataclass", "types.new_class")

# The functions that build a class from names given as data.
READ_BUILDERS = ("collections.namedtuple", "typing.NamedTuple")

# The functions called out of sight when used as a value.
BUILDER_FUNCTIONS = (*READ_BUILDERS, *UNREAD_BUILDERS)

# The classes whose instances take their attributes from keywords, or from a mapping.
NAMESPACE_CLASSES = (
    "argparse.Namespace",
    "types.SimpleNamespace",
    "unittest.mock.AsyncMock",
    "unittest.mock.MagicMock",
    "unittest.mock.Mock",
    "unittest.mock.NonCallableMock",
)

# The functions that take an attribute's name as data and give back what calls it.
NAME_READERS = ("_operator.attrgetter", "operator.attrgetter")
NAME_CALLERS = ("_operator.methodcaller", "operator.methodcaller")
NAME_FUNCTIONS = ("builtins.getattr", *NAME_READERS, *NAME_CALLERS)

# The callees whose first argument stays what it is: no attribute of it is called by them.
MODULE_READERS = ("builtins.delattr", "builtins.getattr", "builtins.hasattr", "builtins.setattr")

# The methods that receive their class as the first parameter without @classmethod.
CLASS_RECEIVERS = ("__class_getitem__", "__init_subclass__", "__new__")


def outside_object(repo: _Repo, module: str, node: ast.expr) -> object | None:
    """The builtin or standard-library object a name or dotted name denotes through the module's imports, or None."""
    if not isinstance(node, (ast.Name, ast.Attribute)):
        return None
    reference = repo.references[module].get(node)
    if isinstance(node, ast.Name) and isinstance(reference, rename_scopes.Unresolved) and reference.kind == "builtin":
        return getattr(builtins, node.id, None)
    parent, _, name = (_qualified(node, repo.imports[module]) or "").rpartition(".")
    if not parent:
        return None
    return getattr(_stdlib_module(parent), name, None)


def _defined_name(found: object) -> str:
    """The <module>.<qualified name> an object was defined under, whatever name reaches it; "" for none."""
    if found is None:
        return ""
    return f"{getattr(found, '__module__', '')}.{getattr(found, '__qualname__', '')}"


def repo_class(repo: _Repo, module: str, node: ast.expr) -> rename_scopes.Binding | None:
    """The repo class a name or dotted name denotes, through re-exports, or None."""
    reference = repo.references[module].get(node)
    if isinstance(reference, rename_scopes.Binding) and repo.hierarchy.is_class(reference):
        return reference
    if not isinstance(node, (ast.Name, ast.Attribute)):
        return None
    return repo.hierarchy.base_class(module, node)


def builds_class(repo: _Repo, module: str, callee: ast.expr) -> tuple[str, bool]:
    """The TYPE_BUILDERS row a callee denotes ("" for none) and whether the callee is a repo class: an Enum class or
    subclass, a metaclass, namedtuple or NamedTuple."""
    found = outside_object(repo, module, callee)
    if _defined_name(found) in READ_BUILDERS:
        return _defined_name(found).rpartition(".")[2], False
    kinds = [found]
    cls = repo_class(repo, module, callee)
    if cls is not None:
        for owner in repo.hierarchy.mro(cls):
            node = repo.hierarchy.node(owner)
            kinds += [outside_object(repo, owner.module, b) for b in (node.bases if node is not None else [])]
    for kind in kinds:
        if isinstance(kind, enum.EnumType):
            return "Enum", cls is not None
        if isinstance(kind, type) and issubclass(kind, type):
            return "type", cls is not None
    return "", cls is not None


def unread_forms(repo: _Repo) -> list[tuple[str, _Site]]:
    """P-FORMS: every call that builds a class's attributes or members in a form _built_names does not read, and every
    builder function used as a value."""
    found: list[tuple[str, _Site]] = []
    for module in sorted(repo.index):
        for call in repo.calls[module]:
            if _is_unread(repo, module, call) or _is_unread_attributes(repo, module, call):
                found.append((f"{ast.unparse(call.func)}(…)", repo.site(module, call)))
        tree = repo.index[module].tree
        found += [
            (f"{ast.unparse(call.func)}(…)", repo.site(module, call)) for call in _unread_forwards(repo, module, tree)
        ]
        typed, assigned = _typed_and_assigned(tree)
        for node in _value_uses(tree):
            if id(node) in repo.callees or id(node) in typed:
                continue
            kind = outside_object(repo, module, node)
            if (
                _defined_name(kind) in (*BUILDER_FUNCTIONS, *NAMESPACE_CLASSES)
                or isinstance(kind, enum.EnumType)
                or (isinstance(kind, type) and issubclass(kind, type))
                or (id(node) in assigned and builds_class(repo, module, node)[0])
            ):
                found.append((f"{ast.unparse(node)} used as a value", repo.site(module, node)))
    return sorted(found, key=lambda f: (f[1].path, f[1].line, f[0]))


def _is_unread(repo: _Repo, module: str, call: ast.Call) -> bool:
    if _defined_name(outside_object(repo, module, call.func)) in UNREAD_BUILDERS:
        return True
    builder, is_repo = builds_class(repo, module, call.func)
    if not builder:
        return False
    starred = any(isinstance(a, ast.Starred) for a in call.args) or any(k.arg is None for k in call.keywords)
    names = _names_argument(call, builder)
    if builder == "Enum" and is_repo:
        return starred or names is not None
    return starred or (names is not None and not _is_literal(names))


def _is_unread_attributes(repo: _Repo, module: str, call: ast.Call) -> bool:
    """A call that sets an object's attributes from a mapping (a namespace class given ** or a positional argument, or
    an object_hook), or a metaclass's __new__ or __call__ that builds a class."""
    callee = call.func
    if any(k.arg == "object_hook" for k in call.keywords):
        return True
    mapped = any(k.arg is None and not is_literal_mapping(k.value) for k in call.keywords)
    defined = _defined_name(outside_object(repo, module, callee))
    if defined in NAMESPACE_CLASSES:
        return mapped or (defined == "types.SimpleNamespace" and bool(call.args))
    if not isinstance(callee, ast.Attribute) or callee.attr not in ("__new__", "__call__"):
        return False
    if builds_class(repo, module, callee.value)[0] == "type":
        return True
    is_super = isinstance(callee.value, ast.Call) and ast.unparse(callee.value.func) == "super"
    return is_super and len(call.args) >= 4


def _unread_forwards(repo: _Repo, module: str, tree: ast.Module) -> list[ast.Call]:
    """Every ** call of a local, a parameter, an unbound name or a computed expression, other than one that passes on
    the ** parameter of a function around it, or a literal mapping."""
    found: list[ast.Call] = []
    pending: list[tuple[ast.AST, frozenset[str]]] = [(tree, frozenset())]
    while pending:
        node, forwarded = pending.pop()
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.Lambda)) and node.args.kwarg is not None:
            forwarded |= {node.args.kwarg.arg}
        if isinstance(node, ast.Call) and _is_unresolved_builder(repo, module, node.func):
            mappings = [k.value for k in node.keywords if k.arg is None]
            if any(not is_literal_mapping(m) and not (isinstance(m, ast.Name) and m.id in forwarded) for m in mappings):
                found.append(node)
        pending += [(child, forwarded) for child in ast.iter_child_nodes(node)]
    return found


def _is_unresolved_builder(repo: _Repo, module: str, callee: ast.expr) -> bool:
    """A callee that is no repo function or class, no object outside the repo and no method of a dict."""
    if not isinstance(callee, (ast.Name, ast.Attribute)):
        return True
    reference = repo.references[module].get(callee)
    if reference is None or _is_repo_callable(repo, reference):
        return False
    if isinstance(reference, rename_scopes.Unresolved) and reference.kind in rename_scopes.OUTSIDE_KINDS:
        return False
    return not (isinstance(callee, ast.Attribute) and _is_dict(repo, module, callee.value))


def _is_dict(repo: _Repo, module: str, receiver: ast.expr) -> bool:
    """A local every binding of which is an assignment of a dict display, a dict comprehension or a dict(…) call."""
    references = repo.references[module]
    binding = references.get(receiver)
    if not isinstance(receiver, ast.Name) or not isinstance(binding, rename_scopes.Binding) or binding.holder != 0:
        return False
    tree = repo.index[module].tree
    table = rename_scopes.symbol_table_at(repo.index[module].table, binding.scope)
    if table is None or table.lookup(binding.name).is_parameter() or _binds_by_spelling(tree, binding.name):
        return False
    stores = {id(n) for n, r in references.items() if r == binding and not isinstance(n.ctx, ast.Load)}
    for node in ast.walk(tree):
        if not isinstance(node, (ast.Assign, ast.AnnAssign)) or node.value is None:
            continue
        built = isinstance(node.value, (ast.Dict, ast.DictComp)) or (
            isinstance(node.value, ast.Call)
            and _defined_name(outside_object(repo, module, node.value.func)) == "builtins.dict"
        )
        if built:
            stores -= {id(t) for t in (node.targets if isinstance(node, ast.Assign) else [node.target])}
    return not stores


def _binds_by_spelling(tree: ast.Module, name: str) -> bool:
    """The module binds the name somewhere other than by a name expression or a parameter: an import, a def, a class, an
    except or match name."""
    for node in ast.walk(tree):
        match node:
            case ast.ExceptHandler(name=bound) | ast.MatchAs(name=bound) | ast.MatchStar(name=bound):
                found = bound
            case ast.FunctionDef(name=bound) | ast.AsyncFunctionDef(name=bound) | ast.ClassDef(name=bound):
                found = bound
            case ast.MatchMapping(rest=bound):
                found = bound
            case ast.alias(name=imported, asname=bound):
                found = bound or imported.partition(".")[0]
            case _:
                continue
        if found == name:
            return True
    return False


def is_literal_mapping(mapping: ast.expr) -> bool:
    """A dict display every key of which is a string: its names are read where they stand."""
    return isinstance(mapping, ast.Dict) and all(
        isinstance(k, ast.Constant) and isinstance(k.value, str) for k in mapping.keys
    )


def _typed_and_assigned(tree: ast.Module) -> tuple[set[int], set[int]]:
    """The expressions a class statement takes as its metaclass, and those an assignment gives a name."""
    typed: set[int] = set()
    assigned: set[int] = set()
    for node in ast.walk(tree):
        if isinstance(node, ast.ClassDef):
            typed |= {id(k.value) for k in node.keywords if k.arg == "metaclass"}
        elif isinstance(node, (ast.Assign, ast.AnnAssign, ast.NamedExpr)) and node.value is not None:
            assigned.add(id(node.value))
    return typed, assigned


def _is_literal(names: ast.expr) -> bool:
    """A string, a list or tuple of strings or of pairs that start with one, or a dict with string keys."""
    if isinstance(names, ast.Constant):
        return isinstance(names.value, str)
    parts: list[ast.expr | None] = []
    if isinstance(names, (ast.List, ast.Tuple)):
        parts += [e.elts[0] if isinstance(e, (ast.List, ast.Tuple)) and e.elts else e for e in names.elts]
    elif isinstance(names, ast.Dict):
        parts += names.keys
    else:
        return False
    return all(isinstance(p, ast.Constant) and isinstance(p.value, str) for p in parts)


def _value_uses(tree: ast.Module) -> list[ast.Name | ast.Attribute]:
    """Every name or dotted name read as a value: not inside an annotation, a class statement's base, an isinstance or
    issubclass class argument, an except type, a class pattern, nor before a dot."""
    skipped: set[int] = set()
    for node in ast.walk(tree):
        types_only: list[ast.expr | None] = []
        if isinstance(node, ast.ClassDef):
            skipped |= {id(b) for b in node.bases}
        elif isinstance(node, (ast.arg, ast.AnnAssign)):
            types_only.append(node.annotation)
        elif isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            types_only.append(node.returns)
        elif isinstance(node, ast.ExceptHandler):
            types_only.append(node.type)
        elif isinstance(node, ast.MatchClass):
            types_only.append(node.cls)
        elif isinstance(node, ast.Attribute):
            skipped.add(id(node.value))
        elif (
            isinstance(node, ast.Call)
            and isinstance(node.func, ast.Name)
            and node.func.id in ("isinstance", "issubclass")
        ):
            types_only += node.args[1:2]
        for part in types_only:
            if part is not None:
                skipped |= {id(n) for n in ast.walk(part)}
    return [
        n
        for n in ast.walk(tree)
        if isinstance(n, (ast.Name, ast.Attribute)) and isinstance(n.ctx, ast.Load) and id(n) not in skipped
    ]


def parameter_escapes(repo: _Repo, function: rename_scopes.Binding, spelling: str) -> list[tuple[str, _Site]]:
    """P-PARAM: the shapes through which a keyword may reach the function unseen: its decorator, its bound method used
    as a value, its class used as a value (for __init__ and __new__)."""
    found: list[tuple[str, _Site]] = []
    for decorator in [d for definition in _function_nodes(repo, function) for d in definition.decorator_list]:
        reference = repo.references[function.module].get(decorator)
        builtin = isinstance(reference, rename_scopes.Unresolved) and reference.kind == "builtin"
        if not (builtin and ast.unparse(decorator) in TYPED_DECORATORS):
            found.append((f"the decorator {ast.unparse(decorator)}", repo.site(function.module, decorator)))
    found += _named_calls(repo, function.name, spelling)
    cls = _owner_class(function) if function.scope else None
    if cls is not None and repo.hierarchy.is_class(cls):
        found += _method_values(repo, cls, function)
        if function.name in ("__init__", "__new__"):
            found += class_escapes(repo, cls, spelling) + _computed_class_calls(repo, cls, spelling)
            found += [
                c for owner in sorted({cls, *repo.subclasses(cls)}) for c in _open_calls(repo, owner.name, spelling)
            ]
    elif not function.scope:
        found += module_values(repo, [function]) + _open_calls(repo, function.name, spelling)
    return sorted(set(found), key=lambda f: (f[1].path, f[1].line, f[0]))


def _named_calls(repo: _Repo, name: str, spelling: str) -> list[tuple[str, _Site]]:
    """Every getattr or operator.attrgetter spelling the name, every operator.methodcaller spelling it with the
    keyword or **, each of the three used as a value, and every call passing the keyword or ** to a getattr of a
    computed name."""
    found: list[tuple[str, _Site]] = []
    for module in sorted(repo.index):
        found += [
            (f"{ast.unparse(node)} used as a value", repo.site(module, node))
            for node in _value_uses(repo.index[module].tree)
            if id(node) not in repo.callees and _defined_name(outside_object(repo, module, node)) in NAME_FUNCTIONS
        ]
        for call in repo.calls[module]:
            passes = any(k.arg in (spelling, None) for k in call.keywords)
            defined = _defined_name(outside_object(repo, module, call.func))
            if defined == "builtins.getattr" and len(call.args) >= 2:
                spelled = _may_spell(call.args[1:2], name, computed=False)
            elif defined in NAME_READERS:
                spelled = _may_spell(call.args, name, computed=False)
            else:
                spelled = defined in NAME_CALLERS and passes and _may_spell(call.args[:1], name, computed=True)
            if spelled:
                found.append((ast.unparse(call), repo.site(module, call)))
            inner = call.func
            if (
                passes
                and isinstance(inner, ast.Call)
                and _defined_name(outside_object(repo, module, inner.func)) == "builtins.getattr"
                and _may_spell(inner.args[1:2], name, computed=True)
                and not _may_spell(inner.args[1:2], name, computed=False)
            ):
                found.append((ast.unparse(inner), repo.site(module, call)))
    return found


def _may_spell(names: list[ast.expr], name: str, *, computed: bool) -> bool:
    """A string among the arguments that is the name or a dotted path holding it; with computed, also anything but a
    string."""
    for node in names:
        if isinstance(node, ast.Constant) and isinstance(node.value, str):
            if name in node.value.split("."):
                return True
        elif computed:
            return True
    return False


def module_values(repo: _Repo, owned: list[rename_scopes.Binding]) -> list[tuple[str, _Site]]:
    """Every use as a value of a module that declares one of the module-level bindings, of a package that holds it, or
    of a module that re-exports one; an argument of getattr, hasattr, setattr, delattr or patch.object is none."""
    found: list[tuple[str, _Site]] = []
    for module in sorted(repo.index):
        read: set[int] = set()
        tree = repo.index[module].tree
        dictionaries = {id(n.value) for n in ast.walk(tree) if isinstance(n, ast.Attribute) and n.attr == "__dict__"}
        for call in repo.calls[module]:
            patches = _qualified(call.func, repo.imports[module]) == "unittest.mock.patch.object"
            if patches or _defined_name(outside_object(repo, module, call.func)) in MODULE_READERS:
                read |= {id(a) for a in call.args[:1]}
        for node in _value_uses(repo.index[module].tree):
            reference = repo.references[module].get(node)
            if (
                isinstance(reference, rename_scopes.RepoModule)
                and id(node) not in read
                and any(_holds(repo, reference.module, binding) for binding in owned)
            ):
                found.append((f"the module {ast.unparse(node)} used as a value", repo.site(module, node)))
        for node, reference in repo.references[module].items():
            if (
                isinstance(reference, rename_scopes.RepoModule)
                and id(node) in dictionaries
                and any(_holds(repo, reference.module, binding) for binding in owned)
            ):
                found.append((f"the module {ast.unparse(node)} used as a value", repo.site(module, node)))
    return found


def _holds(repo: _Repo, module: str, binding: rename_scopes.Binding) -> bool:
    """The module is the binding's, a package around it, or binds it by an import."""
    if binding.scope:
        return False
    if binding.module == module or binding.module.startswith(f"{module}."):
        return True
    if module not in repo.index:
        return False
    names = {
        alias.asname or alias.name
        for node in ast.walk(repo.index[module].tree)
        if isinstance(node, ast.ImportFrom)
        for alias in node.names
    }
    return any(repo.hierarchy._reexported(rename_scopes.Binding(module, (), name)) == binding for name in sorted(names))


def _open_calls(repo: _Repo, name: str, spelling: str) -> list[tuple[str, _Site]]:
    """Every call of an unresolved .<name> that passes the keyword or **."""
    return [
        (f"the call {ast.unparse(call.func)}(…)", repo.site(module, call))
        for module in sorted(repo.index)
        for call in repo.calls[module]
        if isinstance(call.func, ast.Attribute)
        and call.func.attr == name
        and _is_open(repo.references[module].get(call.func))
        and any(k.arg in (spelling, None) for k in call.keywords)
    ]


def _method_values(repo: _Repo, cls: rename_scopes.Binding, function: rename_scopes.Binding) -> list[tuple[str, _Site]]:
    """Every .<method> read and not called that may be the method's: unresolved, or a class's in its family (DA-12
    judges the method's own)."""
    family = {*repo.hierarchy.mro(cls), *repo.subclasses(cls)}
    found: list[tuple[str, _Site]] = []
    for module in sorted(repo.index):
        for node, reference in repo.references[module].items():
            if (
                not isinstance(node, ast.Attribute)
                or node.attr != function.name
                or not isinstance(node.ctx, ast.Load)
                or id(node) in repo.callees
                or reference == function
            ):
                continue
            kin = isinstance(reference, rename_scopes.Binding) and bool(reference.scope)
            if _is_open(reference) or (kin and _owner_class(reference) in family):
                found.append((f"the bound method {ast.unparse(node)} used as a value", repo.site(module, node)))
    return found


def class_escapes(repo: _Repo, cls: rename_scopes.Binding, spelling: str) -> list[tuple[str, _Site]]:
    """Every use of the class or a subclass of it as a value (its module's and its methods' cls included), each
    decorator on one that is not a dataclass's, and each call that may name one as a string."""
    family = {cls, *repo.subclasses(cls)}
    found: list[tuple[str, _Site]] = []
    for owner in sorted(family):
        node = repo.hierarchy.node(owner)
        for decorator in node.decorator_list if node is not None else []:
            target = decorator.func if isinstance(decorator, ast.Call) else decorator
            if outside_object(repo, owner.module, target) is not dataclasses.dataclass:
                found.append((f"the decorator {ast.unparse(decorator)}", repo.site(owner.module, decorator)))
    for module in sorted(repo.index):
        for node in _value_uses(repo.index[module].tree):
            if id(node) not in repo.callees and repo_class(repo, module, node) in family:
                found.append((f"the class {ast.unparse(node)} used as a value", repo.site(module, node)))
    found += module_values(repo, sorted(family)) + _class_receiver_values(repo, cls)
    for name in sorted({owner.name for owner in family}):
        found += _named_calls(repo, name, spelling)
    return sorted(set(found), key=lambda f: (f[1].path, f[1].line, f[0]))


def _class_receiver_values(repo: _Repo, cls: rename_scopes.Binding) -> list[tuple[str, _Site]]:
    """Every use as a value of the class a method of the class, its bases or its subclasses receives (cls), other than
    as the argument of a __new__ call."""
    family = {*repo.hierarchy.mro(cls), *repo.subclasses(cls)}
    found: list[tuple[str, _Site]] = []
    for module in sorted({owner.module for owner in family}):
        passed = {
            id(call.args[0])
            for call in repo.calls[module]
            if isinstance(call.func, ast.Attribute) and call.func.attr == "__new__" and call.args
        }
        for node in _value_uses(repo.index[module].tree):
            reference = repo.references[module].get(node)
            if (
                id(node) not in repo.callees
                and id(node) not in passed
                and isinstance(reference, rename_scopes.Binding)
                and repo.hierarchy.receiver_class(reference) in family
                and _receives_class(repo, _owner_class(reference))
            ):
                found.append((f"the class {ast.unparse(node)} used as a value", repo.site(module, node)))
    return found


def _receives_class(repo: _Repo, method: rename_scopes.Binding) -> bool:
    return method.name in CLASS_RECEIVERS or any(
        isinstance(d, ast.Name) and d.id == "classmethod"
        for definition in _function_nodes(repo, method)
        for d in definition.decorator_list
    )


def _computed_class_calls(repo: _Repo, cls: rename_scopes.Binding, spelling: str) -> list[tuple[str, _Site]]:
    """Every call passing the keyword, or **, to type(x), x.__class__ or the first parameter of a method of the class,
    its bases or its subclasses: a class no keyword rewrite sees."""
    family = {*repo.hierarchy.mro(cls), *repo.subclasses(cls)}
    found: list[tuple[str, _Site]] = []
    for module in sorted(repo.index):
        references = repo.references[module]
        for call in repo.calls[module]:
            if not any(k.arg in (spelling, None) for k in call.keywords):
                continue
            callee = call.func
            computed = (isinstance(callee, ast.Attribute) and callee.attr == "__class__") or (
                isinstance(callee, ast.Call)
                and len(callee.args) == 1
                and _defined_name(outside_object(repo, module, callee.func)) == "builtins.type"
            )
            own = isinstance(callee, ast.Name) and repo.hierarchy.receiver_class(references.get(callee)) in family
            if computed or own:
                found.append((f"the class {ast.unparse(callee)} used as a value", repo.site(module, call)))
    return found


def _function_nodes(repo: _Repo, function: rename_scopes.Binding) -> list[ast.FunctionDef | ast.AsyncFunctionDef]:
    """Every def a function binding's scope holds under its name (an if/else may hold two)."""
    bodies: list[list[ast.stmt]] = [repo.index[function.module].tree.body]
    for name in function.scope:
        bodies = [n.body for body in bodies for n in _scope_definitions(body) if n.name == name]
    return [
        n
        for body in bodies
        for n in _scope_definitions(body)
        if n.name == function.name and not isinstance(n, ast.ClassDef)
    ]


def _scope_definitions(body: list[ast.stmt]) -> list[ast.FunctionDef | ast.AsyncFunctionDef | ast.ClassDef]:
    """The defs and classes a scope's statements bind, through if, try, with, loop and match blocks."""
    found: list[ast.FunctionDef | ast.AsyncFunctionDef | ast.ClassDef] = []
    pending: list[ast.AST] = list(reversed(body))
    while pending:
        node = pending.pop()
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            found.append(node)
        elif isinstance(node, (ast.stmt, ast.ExceptHandler, ast.match_case)):
            pending += reversed(list(ast.iter_child_nodes(node)))
    return found
