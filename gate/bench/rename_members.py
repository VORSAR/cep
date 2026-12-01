"""The Python proof's members (S1.1c-12 design note v4 §3.4, §3.5): a Class.member entry linked to its overrides in
repo subclasses, and refused where another owner spells its old or new name (the owner's strict decision: no
class-private extension), where a class attribute is also an instance attribute, or where a dataclass or NamedTuple
field's keyword cannot be bound to a class; a parameter entry refused where its function is used as a value or an
unresolved .f(…) call passes the keyword or ** (DA-12). Standard library only."""

import ast
import builtins
import dataclasses
import fnmatch
import functools
import importlib
import posixpath
import symtable
import sys
import unittest
import warnings
from typing import TypeIs

from gate.bench import rename_escapes, renamecheck

# The callables that turn a dataclass's field names into data.
FIELD_DATA_FUNCTIONS = ("dataclasses.asdict", "dataclasses.astuple", "dataclasses.fields")

# The NamedTuple attributes that turn its field names into data.
NAMEDTUPLE_DATA_ATTRIBUTES = ("_asdict", "_field_defaults", "_fields", "_make")

# The builtins whose second argument is an attribute name spelled as a string.
ATTRIBUTE_NAME_FUNCTIONS = ("delattr", "getattr", "hasattr", "setattr")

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

# The module file names unittest discovery loads tests from.
TEST_MODULE_PATTERN = "test*.py"

# Standard-library modules whose import has a side effect (prints or opens a browser); never imported for a lookup.
UNIMPORTED_MODULES = frozenset({"antigravity", "this", "__main__"})


@dataclasses.dataclass(frozen=True)
class _Site:
    """One place in a module: its repo-relative path and line."""

    path: str
    line: int


class _Repo:
    """Every tracked module's references, classes, external imports and calls, computed once per proof."""

    def __init__(self, index: dict[str, renamecheck.PyModule]) -> None:
        self.index = index
        self.hierarchy = renamecheck.Hierarchy(index)
        self.references = {m: renamecheck.references(index, m, self.hierarchy) for m in sorted(index)}
        self.classes = self._classes()
        self.imports = {m: _external_imports(index, index[m].tree) for m in sorted(index)}
        self.calls = {m: [n for n in ast.walk(index[m].tree) if isinstance(n, ast.Call)] for m in sorted(index)}
        self.callees = {id(c.func) for calls in self.calls.values() for c in calls}
        self.unresolved = {r.spelling for refs in self.references.values() for r in refs.values() if _is_open(r)}

    def _classes(self) -> list[renamecheck.Binding]:
        """Every class statement of every module, at any depth, sorted."""
        found: list[renamecheck.Binding] = []
        for module in sorted(self.index):
            pending: list[tuple[tuple[str, ...], list[ast.stmt]]] = [((), self.index[module].tree.body)]
            while pending:
                path, body = pending.pop()
                for statement in body:
                    if isinstance(statement, (ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)):
                        if isinstance(statement, ast.ClassDef):
                            found.append(renamecheck.Binding(module, path, statement.name))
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
        return rename_escapes.unread_forms(self)

    def subclasses(self, cls: renamecheck.Binding) -> list[renamecheck.Binding]:
        return [c for c in self.classes if c != cls and cls in self.hierarchy.mro(c)]

    def class_owners(self, spelling: str) -> list[renamecheck.Binding]:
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
                if renamecheck.resolve_scope_path(self.index[m], (spelling,)) is not None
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

    def unresolved_base(self, cls: renamecheck.Binding) -> tuple[ast.expr, _Site] | None:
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
        if not isinstance(root, renamecheck.Unresolved) or root.kind not in renamecheck.OUTSIDE_KINDS:
            return False
        if root.kind == "builtin":
            return isinstance(base, ast.Name) and isinstance(getattr(builtins, base.id, None), type)
        qualified = _qualified(base, self.imports[module])
        parent, _, name = (qualified or "").rpartition(".")
        found = getattr(_stdlib_module(parent), name, None) if parent else None
        return isinstance(found, type) or hasattr(found, "__mro_entries__")


def _is_open(reference: renamecheck.Reference | None) -> bool:
    """An unresolved attribute, ?.attr."""
    return isinstance(reference, renamecheck.Unresolved) and reference.kind == "attribute"


def _external_imports(index: dict[str, renamecheck.PyModule], tree: ast.Module) -> dict[str, str]:
    """Each name an import of a module outside the repo binds, anywhere in the module, mapped to its dotted target."""
    bound: dict[str, str] = {}
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            for alias in node.names:
                if renamecheck.is_repo_module(index, alias.name):
                    continue
                top = alias.name.partition(".")[0]
                bound[alias.asname or top] = alias.name if alias.asname else top
        elif isinstance(node, ast.ImportFrom) and node.module and not node.level:
            if renamecheck.is_repo_module(index, node.module):
                continue
            for alias in node.names:
                if alias.name != "*":
                    bound[alias.asname or alias.name] = f"{node.module}.{alias.name}"
    return bound


def _stdlib_module(name: str) -> object | None:
    """The standard-library module a dotted import names (a module, or a module's attribute that is a module); None
    for anything else."""
    top = name.partition(".")[0]
    if top not in sys.stdlib_module_names or top in UNIMPORTED_MODULES:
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


def _member_key(binding: renamecheck.Binding) -> str:
    """<module>:<scope path>.<name>: a class member's key, or a class's."""
    return f"{binding.module}:{'.'.join((*binding.scope, binding.name))}"


def _owner_class(member: renamecheck.Binding) -> renamecheck.Binding:
    """The class a member binding (scope the class's path) belongs to."""
    return renamecheck.Binding(member.module, member.scope[:-1], member.scope[-1])


def member_refusals(
    index: dict[str, renamecheck.PyModule],
    rmap: renamecheck.RenameMap,
    resolved: list[tuple[int, renamecheck.Binding]],
) -> tuple[list[str], list[str]]:
    """The refusals and the linked lines of every Class.member and parameter entry (design note §3.4, §3.5), in
    entry order."""
    repo = _Repo(index)
    listed = {binding: rmap.py[i].to for i, binding in resolved}
    refused: list[str] = []
    linked: list[str] = []
    for i, binding in resolved:
        entry = rmap.py[i]
        key = f"{entry.module}:{entry.object}"
        if binding.holder < 0 and _is_test(repo, binding, entry.to):
            refused.append(f"py[{i}]: {key}: {binding.name} → {entry.to} renames a test (unittest finds tests by name)")
        if not binding.scope:
            refused += _untyped_refusals(repo, (i, key), binding)
            continue
        holder = _owner_class(binding)
        if binding.holder < 0 and repo.hierarchy.is_class(holder):
            member_refused, member_linked = _member_refusals(repo, listed, (i, key, entry.to), binding)
            refused += member_refused
            linked += member_linked
        elif binding.holder == 0:
            refused += _parameter_refusals(repo, (i, key), binding)
    return refused, linked


def _untyped_refusals(repo: _Repo, entry: tuple[int, str], binding: renamecheck.Binding) -> list[str]:
    """P2 (the owner's answer 1 of 2026-12-01): a module-level function or class is refused while any ?.<old> exists
    in a tracked module, at its first site: the receiver may be the object's module."""
    if binding.holder >= 0 or not _is_function_or_class(repo, binding):
        return []
    at = repo.untyped_attributes.get(binding.name)
    if at is None:
        return []
    i, key = entry
    return [
        f"py[{i}]: {key}: x.{binding.name} at {at.path}:{at.line} has a receiver the proof cannot type; it may be this "
        "object"
    ]


def _is_function_or_class(repo: _Repo, binding: renamecheck.Binding) -> bool:
    """A class binding, or a def's."""
    if repo.hierarchy.is_class(binding):
        return True
    table = renamecheck.symbol_table_at(repo.index[binding.module].table, (*binding.scope, binding.name))
    return table is not None and table.get_type() == symtable.SymbolTableType.FUNCTION


def _is_test(repo: _Repo, binding: renamecheck.Binding, to: str) -> bool:
    """F-TEST: a class deriving from unittest.TestCase (directly or through repo bases), or a def whose old or new name
    starts with test in a test*.py module or in such a class."""
    if repo.hierarchy.is_class(binding):
        return _is_test_case(repo, binding)
    table = renamecheck.symbol_table_at(repo.index[binding.module].table, (*binding.scope, binding.name))
    if table is None or table.get_type() != symtable.SymbolTableType.FUNCTION:
        return False
    if not (binding.name.startswith("test") or to.startswith("test")):
        return False
    in_test_module = fnmatch.fnmatchcase(posixpath.basename(repo.index[binding.module].path), TEST_MODULE_PATTERN)
    return in_test_module or (bool(binding.scope) and _is_test_case(repo, _owner_class(binding)))


def _is_test_case(repo: _Repo, cls: renamecheck.Binding) -> bool:
    """A repo class with a unittest.TestCase subclass of the standard library among its MRO's bases."""
    if not repo.hierarchy.is_class(cls):
        return False
    for owner in repo.hierarchy.mro(cls):
        node = repo.hierarchy.node(owner)
        for base in node.bases if node is not None else []:
            parent, _, name = (_qualified(base, repo.imports[owner.module]) or "").rpartition(".")
            found = getattr(_stdlib_module(parent), name, None) if parent else None
            if isinstance(found, type) and issubclass(found, unittest.TestCase):
                return True
    return False


def _member_refusals(
    repo: _Repo, listed: dict[renamecheck.Binding, str], entry: tuple[int, str, str], member: renamecheck.Binding
) -> tuple[list[str], list[str]]:
    i, key, to = entry
    cls = _owner_class(member)
    spelling = member.name
    refused: list[str] = []
    for owner in repo.hierarchy.mro(cls):
        unresolved = repo.unresolved_base(owner)
        if unresolved is not None:
            base, at = unresolved
            refused.append(
                f"py[{i}]: {key}: {_member_key(owner)} has a base the proof cannot resolve ({ast.unparse(base)} at "
                f"{at.path}:{at.line})"
            )
    linked: list[str] = []
    family = {cls}
    for sub in repo.subclasses(cls):
        if not repo.hierarchy.defines(sub, spelling):
            continue
        family.add(sub)
        override = renamecheck.Binding(sub.module, (*sub.scope, sub.name), spelling)
        if listed.get(override) == to:
            linked.append(f"linked {_member_key(override)} -> {to}")
        else:
            refused.append(
                f"py[{i}]: {key} is linked to {_member_key(override)} (overrides it); add it to the map with the "
                "same to"
            )
    family |= {
        base
        for base in repo.hierarchy.mro(cls)
        if listed.get(renamecheck.Binding(base.module, (*base.scope, base.name), spelling)) == to
    }
    for name, excluded, other in ((spelling, family, to), (to, set(), spelling)):
        owners = [f"{_member_key(c)}.{name}" for c in repo.class_owners(name) if c not in excluded]
        owners += repo.outside_owners(name, other)
        if owners:
            refused.append(
                f'py[{i}]: {key}: the attribute "{name}" is also spelled by {owners[0]}; nothing types it apart'
            )
    for name, consequence in (
        (spelling, f", not only to {_member_key(cls)}"),
        (to, f" and could reach {_member_key(cls)}.{to} after the rename"),
    ):
        if name in repo.unresolved:
            refused += [
                f"py[{i}]: {key}: an unresolved ?.{name} may belong to {where} ({at.path}:{at.line}){consequence}"
                for where, at in _dynamic_owners(repo, name)
            ]
    refused += [
        f"py[{i}]: {key}: the tree builds members at run time at {at.path}:{at.line} ({form}); the proof cannot read "
        "their names"
        for form, at in repo.unread_forms
    ]
    node = repo.hierarchy.node(cls)
    if node is not None and spelling in _class_body_names(node) and spelling in _instance_names(node):
        refused.append(
            f'py[{i}]: {key}: "{spelling}" is both a class attribute and an instance attribute of {_member_key(cls)}'
        )
    if node is not None and _is_record(node) and spelling in _fields(node):
        refused += _field_refusals(repo, (i, key), cls, spelling)
        refused += [
            _escape_refusal((i, key), cls, *escape) for escape in rename_escapes.class_escapes(repo, cls, spelling)
        ]
    return refused, linked


def _escape_refusal(entry: tuple[int, str], function: renamecheck.Binding, shape: str, at: _Site) -> str:
    """P-PARAM's text."""
    i, key = entry
    return (
        f"py[{i}]: {key}: a keyword to {_member_key(function)} may reach it through {shape} ({at.path}:{at.line}); the "
        "proof cannot type it"
    )


def _dynamic_owners(repo: _Repo, spelling: str) -> list[tuple[str, _Site]]:
    """P-E6, P-E6b: every place that makes the spelling an attribute of an object built at run time: a keyword to a
    callee that is not a repo function or class; a namedtuple(…) or NamedTuple(…) field, an Enum(…) member or a
    three-argument type(…) attribute; a getattr, setattr, hasattr or delattr name."""
    found: list[tuple[str, _Site]] = []
    for module in sorted(repo.index):
        references = repo.references[module]
        for call in repo.calls[module]:
            callee = ast.unparse(call.func)
            at = repo.site(module, call)
            if (
                any(_spells_keyword(k, spelling) for k in call.keywords)
                and not _is_record_replace(call, repo.imports[module])
                and not _is_repo_callable(repo, references.get(call.func))
            ):
                found.append((f"{callee}({spelling}=…)", at))
            builder, _ = rename_escapes.builds_class(repo, module, call.func)
            if not builder:
                builder = (_qualified(call.func, repo.imports[module]) or callee).rpartition(".")[2]
            if builder in TYPE_BUILDERS and spelling in _built_names(call, builder):
                found.append((f"{callee}(…) {TYPE_BUILDERS[builder][2]} {spelling}", at))
            if (
                isinstance(call.func, ast.Name)
                and call.func.id in ATTRIBUTE_NAME_FUNCTIONS
                and len(call.args) >= 2
                and isinstance(call.args[1], ast.Constant)
                and call.args[1].value == spelling
            ):
                found.append((f'{callee}(…, "{spelling}")', at))
    return sorted(found, key=lambda f: (f[1].path, f[1].line, f[0]))


def _spells_keyword(keyword: ast.keyword, spelling: str) -> bool:
    """<spelling>=…, or ** of a dict display with the spelling among its keys."""
    if keyword.arg is not None:
        return keyword.arg == spelling
    keys = keyword.value.keys if isinstance(keyword.value, ast.Dict) else []
    return any(isinstance(k, ast.Constant) and k.value == spelling for k in keys)


def _is_record_replace(call: ast.Call, imports: dict[str, str]) -> bool:
    """dataclasses.replace(…) or ._replace(…): a call whose keywords are a record's fields (§3.5 judges them)."""
    return _qualified(call.func, imports) == "dataclasses.replace" or (
        isinstance(call.func, ast.Attribute) and call.func.attr == "_replace"
    )


def _is_repo_callable(repo: _Repo, reference: renamecheck.Reference | None) -> bool:
    """A repo class, or a repo def (a function or method)."""
    if not isinstance(reference, renamecheck.Binding) or reference.holder >= 0 or reference.module not in repo.index:
        return False
    if repo.hierarchy.is_class(reference):
        return True
    table = renamecheck.symbol_table_at(repo.index[reference.module].table, (*reference.scope, reference.name))
    return table is not None and table.get_type() == symtable.SymbolTableType.FUNCTION


def _names_argument(call: ast.Call, builder: str) -> ast.expr | None:
    """The argument of a TYPE_BUILDERS call that holds the names, or None."""
    position, keyword, _ = TYPE_BUILDERS[builder]
    if len(call.args) > position:
        return call.args[position]
    return next((k.value for k in call.keywords if keyword is not None and k.arg == keyword), None)


def _built_names(call: ast.Call, builder: str) -> set[str]:
    """The names a TYPE_BUILDERS call spells: a string split on commas and spacing, a list or tuple of strings or of
    (name, …) pairs, or a dict's keys."""
    names = _names_argument(call, builder)
    if isinstance(names, ast.Constant) and isinstance(names.value, str):
        return set(names.value.replace(",", " ").split())
    spelled: list[ast.expr | None] = []
    if isinstance(names, (ast.List, ast.Tuple)):
        spelled += [e.elts[0] if isinstance(e, (ast.List, ast.Tuple)) and e.elts else e for e in names.elts]
    elif isinstance(names, ast.Dict):
        spelled += names.keys
    return {n.value for n in spelled if isinstance(n, ast.Constant) and isinstance(n.value, str)}


def _class_body_names(node: ast.ClassDef) -> set[str]:
    """The names the class body binds to a value: an assignment, an annotated assignment with a value, a def, a
    class."""
    names: set[str] = set()
    for statement in node.body:
        if isinstance(statement, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            names.add(statement.name)
        elif isinstance(statement, ast.Assign):
            names |= {t.id for t in statement.targets if isinstance(t, ast.Name)}
        elif _binds_value(statement):
            names.add(statement.target.id)
    return names


def _binds_value(statement: ast.stmt) -> TypeIs[ast.AugAssign | ast.AnnAssign]:
    """An augmented assignment, or an annotated assignment with a value, of a name (an annotation alone binds no
    value)."""
    if isinstance(statement, ast.AugAssign):
        return isinstance(statement.target, ast.Name)
    return (
        isinstance(statement, ast.AnnAssign) and isinstance(statement.target, ast.Name) and statement.value is not None
    )


def _instance_names(node: ast.ClassDef) -> set[str]:
    """The names a method of the class assigns as <first parameter>.<name>."""
    names: set[str] = set()
    for method in node.body:
        if not isinstance(method, (ast.FunctionDef, ast.AsyncFunctionDef)) or not method.args.args:
            continue
        receiver = method.args.args[0].arg
        for found in ast.walk(method):
            if (
                isinstance(found, ast.Attribute)
                and isinstance(found.ctx, ast.Store)
                and isinstance(found.value, ast.Name)
                and found.value.id == receiver
            ):
                names.add(found.attr)
    return names


def _is_record(node: ast.ClassDef) -> bool:
    """A @dataclass (spelled dataclass or dataclasses.dataclass, called or not) or a NamedTuple subclass."""
    for decorator in node.decorator_list:
        target = decorator.func if isinstance(decorator, ast.Call) else decorator
        if ast.unparse(target) in ("dataclass", "dataclasses.dataclass"):
            return True
    return _is_named_tuple(node)


def _is_named_tuple(node: ast.ClassDef) -> bool:
    """A class with a base spelled NamedTuple or typing.NamedTuple."""
    return any(ast.unparse(base) in ("NamedTuple", "typing.NamedTuple") for base in node.bases)


def _fields(node: ast.ClassDef) -> set[str]:
    """The record's fields: its class-body annotations of a name."""
    return {s.target.id for s in node.body if isinstance(s, ast.AnnAssign) and isinstance(s.target, ast.Name)}


def _field_refusals(repo: _Repo, entry: tuple[int, str], cls: renamecheck.Binding, spelling: str) -> list[str]:
    """§3.5: a replace(…)/_replace(…) keyword another record could own, a keyword to a callee that may be any class,
    and asdict, astuple or fields (for a NamedTuple also ._asdict, ._fields, ._field_defaults or ._make on what can be
    the class or an instance of it) in a module that refers to the class."""
    i, key = entry
    refused: list[str] = []
    node = repo.hierarchy.node(cls)
    named_tuple = node is not None and _is_named_tuple(node)
    others = [c for c in repo.classes if c != cls and _is_record_with(repo, c, spelling)]
    for module in sorted(repo.index):
        imports = repo.imports[module]
        references = repo.references[module]
        for call in repo.calls[module]:
            if not any(k.arg == spelling for k in call.keywords):
                continue
            at = repo.site(module, call)
            is_replace = _is_record_replace(call, imports)
            if is_replace and others:
                refused.append(
                    f"py[{i}]: {key}: replace(…, {spelling}=…) at {at.path}:{at.line} cannot be bound to a class"
                )
            elif not is_replace and _unbound_callee(call.func, references):
                refused.append(
                    f"py[{i}]: {key}: {ast.unparse(call.func)}(…, {spelling}=…) at {at.path}:{at.line} cannot be "
                    "bound to a class"
                )
        if module != cls.module and cls not in references.values():
            continue
        for node in ast.walk(repo.index[module].tree):
            if (isinstance(node, (ast.Name, ast.Attribute)) and _qualified(node, imports) in FIELD_DATA_FUNCTIONS) or (
                named_tuple and _named_tuple_data(repo, references, node, cls)
            ):
                at = repo.site(module, node)
                refused.append(f"py[{i}]: {key}: {ast.unparse(node)} at {at.path}:{at.line} makes the field names data")
    return refused


def _named_tuple_data(
    repo: _Repo, references: dict[ast.expr, renamecheck.Reference], node: ast.AST, cls: renamecheck.Binding
) -> bool:
    """X._asdict, X._fields, X._field_defaults or X._make where X can be the NamedTuple class or an instance of it:
    anything but a repo class, or self or cls of one, whose MRO does not hold the class."""
    if not isinstance(node, ast.Attribute) or node.attr not in NAMEDTUPLE_DATA_ATTRIBUTES:
        return False
    receiver = references.get(node.value)
    owner = receiver if repo.hierarchy.is_class(receiver) else repo.hierarchy.receiver_class(receiver)
    return not isinstance(owner, renamecheck.Binding) or cls in repo.hierarchy.mro(owner)


def _is_record_with(repo: _Repo, cls: renamecheck.Binding, spelling: str) -> bool:
    node = repo.hierarchy.node(cls)
    return node is not None and _is_record(node) and spelling in _fields(node)


def _unbound_callee(callee: ast.expr, references: dict[ast.expr, renamecheck.Reference]) -> bool:
    """A callee that may be any class: a parameter or local, an unbound name, an attribute of no repo class, or a
    computed expression (cls, type(x), factories[k]); a builtin, an external name or a repo object is bound."""
    if not isinstance(callee, (ast.Name, ast.Attribute)):
        return True
    root = references.get(_root(callee))
    if isinstance(root, renamecheck.Unresolved) and root.kind in renamecheck.OUTSIDE_KINDS:
        return False
    found = references.get(callee)
    if isinstance(found, renamecheck.Binding):
        return found.holder >= 0
    return not isinstance(found, renamecheck.RepoModule)


def _parameter_refusals(repo: _Repo, entry: tuple[int, str], parameter: renamecheck.Binding) -> list[str]:
    """DA-12: the function used other than as a direct callee, or, for a method, an unresolved .f(…) call passing the
    keyword or **; then P-PARAM's escapes."""
    i, key = entry
    table = renamecheck.symbol_table_at(repo.index[parameter.module].table, parameter.scope)
    if table is None or not table.lookup(parameter.name).is_parameter():
        return []
    function = _owner_class(parameter)
    method = bool(function.scope) and repo.hierarchy.is_class(_owner_class(function))
    sites: list[tuple[str, int, int, str]] = []
    for module in sorted(repo.index):
        path = repo.index[module].path
        references = repo.references[module]
        for node, reference in references.items():
            if reference == function and id(node) not in repo.callees:
                sites.append((path, node.lineno, node.col_offset, function.name))
        for call in repo.calls[module]:
            if _patches(call, function, references):
                sites.append((path, call.lineno, call.col_offset, function.name))
            elif (
                method
                and isinstance(call.func, ast.Attribute)
                and call.func.attr == function.name
                and _is_open(references.get(call.func))
                and any(k.arg in (parameter.name, None) for k in call.keywords)
            ):
                sites.append((path, call.lineno, call.col_offset, ast.unparse(call.func)))
    return [
        f"py[{i}]: {key}: {name} is used as a value at {path}:{line}; a keyword call through it cannot be bound"
        for path, line, _, name in sorted(sites)
    ] + [
        _escape_refusal(entry, function, *escape)
        for escape in rename_escapes.parameter_escapes(repo, function, parameter.name)
    ]


def _patches(call: ast.Call, function: renamecheck.Binding, references: dict[ast.expr, renamecheck.Reference]) -> bool:
    """patch.object(<the function's module or class>, "<name>", …)."""
    if not ast.unparse(call.func).endswith("patch.object") or len(call.args) < 2:
        return False
    target, name = call.args[0], call.args[1]
    if not (isinstance(name, ast.Constant) and name.value == function.name):
        return False
    owner = references.get(target)
    if not function.scope:
        return owner == renamecheck.RepoModule(function.module)
    return owner == _owner_class(function)
