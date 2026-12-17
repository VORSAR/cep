"""The Python rename proof's index and name resolution: every tracked module's tree and symbol table, each py[] entry
resolved to its binding, each binding's symbolic key and the references that name it."""

import ast
import builtins
import contextlib
import dataclasses
import importlib
import io
import os
import symtable
import sys
import tempfile
import types

from gate.bench import rename_map, rename_ownnames

# The Python proof's index: every tracked module's tree and symbol table, each py[] entry resolved to its binding, and
# each binding's symbolic key.

# The symbol-table names of a function's child scopes that hold its locals: generator expressions and lambdas (list,
# set and dict comprehensions are inlined into the function under Python 3.15, PEP 709).
CHILD_SCOPE_NAMES = ("<genexpr>", "<lambda>")

LAMBDA_SCOPE_NAME = "<lambda>"


@dataclasses.dataclass(frozen=True, order=True)
class Binding:
    """One Python binding, named by its before-side spellings: a module-level name (scope ()), a class member or a
    nested def or class (scope the path to its class or function; holder -1), or a parameter or local of the function
    at scope (holder its binding scope's index among the function's scopes: 0 the function's own, 1… its
    generator-expression and lambda child scopes in source order)."""

    module: str
    scope: tuple[str, ...]
    name: str
    holder: int = -1


@dataclasses.dataclass(frozen=True)
class PyModule:
    """One tracked module: its repo-relative path, its tree and its symbol table."""

    module: str
    path: str
    tree: ast.Module
    table: symtable.SymbolTable


def module_of_path(path: str) -> str:
    """The dotted module of a repo-relative .py path; a package's __init__.py is the package."""
    parts = path.removesuffix(".py").split("/")
    if parts[-1] == "__init__" and len(parts) > 1:
        parts.pop()
    return ".".join(parts)


def index_modules(sources: dict[str, str]) -> dict[str, PyModule]:
    """Every .py path of sources indexed by its dotted module."""
    index: dict[str, PyModule] = {}
    for path in sorted(sources):
        if not path.endswith(".py"):
            continue
        name = module_of_path(path)
        text = sources[path]
        index[name] = PyModule(name, path, ast.parse(text, path), symtable.symtable(text, path, "exec"))
    return index


DEFINITION_SCOPE_TYPES = (symtable.SymbolTableType.CLASS, symtable.SymbolTableType.FUNCTION)


def named_children(table: symtable.SymbolTable, name: str) -> list[symtable.SymbolTable]:
    """The class and function scopes table declares as name (a def or class statement), in source order; a generic
    def's or class's scope (PEP 695) is found inside the type-parameter scope that holds it."""
    found: list[symtable.SymbolTable] = []
    for child in table.get_children():
        if child.get_name() != name:
            continue
        if child.get_type() == symtable.SymbolTableType.TYPE_PARAMETERS:
            found.extend(
                c for c in child.get_children() if c.get_name() == name and c.get_type() in DEFINITION_SCOPE_TYPES
            )
        elif child.get_type() in DEFINITION_SCOPE_TYPES:
            found.append(child)
    return found


def type_parameter_scopes(table: symtable.SymbolTable, name: str) -> list[symtable.SymbolTable]:
    """The type-parameter scopes (PEP 695) of the generic defs and classes table declares as name, in source order."""
    return [
        c
        for c in table.get_children()
        if c.get_name() == name and c.get_type() == symtable.SymbolTableType.TYPE_PARAMETERS
    ]


def symbol_table_at(top: symtable.SymbolTable, scope: tuple[str, ...]) -> symtable.SymbolTable | None:
    """The class or function scope at a dotted scope path; the first one when a name is declared more than once."""
    table = top
    for name in scope:
        found = named_children(table, name)
        if not found:
            return None
        table = found[0]
    return table


def symbol_tables_at(top: symtable.SymbolTable, scope: tuple[str, ...]) -> list[symtable.SymbolTable]:
    """Every class or function scope at a dotted scope path, in source order: more than one where a name of the path is
    declared more than once, the first of them symbol_table_at's where that finds one."""
    tables = [top]
    for name in scope:
        tables = [found for table in tables for found in named_children(table, name)]
    return tables


def binding_scopes(function: symtable.SymbolTable) -> list[symtable.SymbolTable]:
    """The function's own scope, then its generator-expression and lambda child scopes (at any depth through such
    scopes) in source order."""
    scopes = [function]
    pending = [c for c in reversed(function.get_children()) if c.get_name() in CHILD_SCOPE_NAMES]
    while pending:
        child = pending.pop()
        scopes.append(child)
        pending.extend(c for c in reversed(child.get_children()) if c.get_name() in CHILD_SCOPE_NAMES)
    return scopes


def _binds(table: symtable.SymbolTable, holder: int, name: str) -> bool:
    """Whether the scope binds name as a parameter or local; a nested def or class in the function's own scope is a
    path element of its own, not a local."""
    try:
        symbol = table.lookup(name)
    except KeyError:
        return False
    if holder == 0 and named_children(table, name):
        return False
    return symbol.is_parameter() or symbol.is_local()


def _is_member(table: symtable.SymbolTable, module: PyModule, scope: tuple[str, ...], name: str) -> bool:
    """Whether the class at scope defines name: a def, class-body assignment or annotation, or self.name = … in one of
    its methods."""
    try:
        symbol = table.lookup(name)
    except KeyError:
        symbol = None
    if symbol is not None and (symbol.is_assigned() or symbol.is_annotated() or symbol.is_imported()):
        return True
    return name in _instance_attributes(module.tree, scope)


def _instance_attributes(tree: ast.Module, scope: tuple[str, ...]) -> set[str]:
    """The names a method of the class at scope assigns as <first parameter>.<name>."""
    body: list[ast.stmt] = tree.body
    found: ast.ClassDef | None = None
    for name in scope:
        found = None
        for statement in body:
            if isinstance(statement, (ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)) and statement.name == name:
                found = statement if isinstance(statement, ast.ClassDef) else None
                body = statement.body
                break
    names: set[str] = set()
    if found is None:
        return names
    for method in found.body:
        if not isinstance(method, (ast.FunctionDef, ast.AsyncFunctionDef)) or not method.args.args:
            continue
        receiver = method.args.args[0].arg
        for node in ast.walk(method):
            if (
                isinstance(node, ast.Attribute)
                and isinstance(node.ctx, ast.Store)
                and isinstance(node.value, ast.Name)
                and node.value.id == receiver
            ):
                names.add(node.attr)
    return names


def resolve_scope_path(module: PyModule, scope: tuple[str, ...]) -> Binding | None:
    """name, Class.member, func.inner and Class.method.inner."""
    parent_scope, name = scope[:-1], scope[-1]
    parent = symbol_table_at(module.table, parent_scope)
    if parent is None:
        return None
    if parent.get_type() == symtable.SymbolTableType.MODULE:
        try:
            symbol = parent.lookup(name)
        except KeyError:
            return None
        bound = symbol.is_assigned() or symbol.is_imported() or bool(named_children(parent, name))
        return Binding(module.module, (), name) if bound else None
    if parent.get_type() == symtable.SymbolTableType.CLASS:
        bound = _is_member(parent, module, parent_scope, name)
    else:
        bound = bool(named_children(parent, name))
    return Binding(module.module, parent_scope, name) if bound else None


def _redefined_prefix(top: symtable.SymbolTable, scope: tuple[str, ...]) -> tuple[str, int]:
    """The first prefix of a scope path whose last element names more than one def or class in its scope (a property
    getter and its setter, a redefined function), with that count; ("", 0) when there is none."""
    table = top
    for i, name in enumerate(scope):
        found = named_children(table, name)
        if len(found) > 1:
            return ".".join(scope[: i + 1]), len(found)
        if not found:
            break
        table = found[0]
    return "", 0


def _resolve_local(module: PyModule, entry: rename_map.PyRename) -> tuple[Binding | None, str]:
    """<scope path>#local[@k]: the binding, or the refusal (without its py[<i>]: prefix)."""
    path = entry.path
    redefined, times = _redefined_prefix(module.table, path.scope)
    if times:
        return None, f"{redefined} is defined {times} times; a local of it cannot be named"
    function = symbol_table_at(module.table, path.scope)
    if function is None or function.get_type() != symtable.SymbolTableType.FUNCTION or path.member:
        return None, ""
    scopes = binding_scopes(function)
    holders = [h for h, table in enumerate(scopes) if _binds(table, h, path.local)]
    if path.ordinal == 0 and len(holders) > 1:
        return None, f"{entry.object} names {len(holders)} objects; add @1 … @{len(holders)}"
    if path.ordinal > 0 and path.ordinal <= len(holders):
        holder = holders[path.ordinal - 1]
    elif path.ordinal == 0 and len(holders) == 1:
        holder = holders[0]
    else:
        return None, ""
    table = scopes[holder]
    if table.get_name() == LAMBDA_SCOPE_NAME and table.lookup(path.local).is_parameter():
        key = f"{entry.module}:{entry.object}"
        return None, f"{key} is a lambda parameter; lambda parameters are not renamed this sprint"
    return Binding(module.module, path.scope, path.local, holder), ""


def resolve_entries(
    index: dict[str, PyModule], rmap: rename_map.RenameMap
) -> tuple[list[tuple[int, Binding]], list[str]]:
    """Every py[] entry resolved to its binding, by entry index, and the refusals."""
    resolved: list[tuple[int, Binding]] = []
    refused: list[str] = []
    for i, entry in enumerate(rmap.py):
        module = index.get(entry.module)
        binding: Binding | None = None
        message = ""
        if module is not None and entry.path.has_local:
            binding, message = _resolve_local(module, entry)
        elif module is not None and not entry.path.member:
            binding = resolve_scope_path(module, entry.path.scope)
        if message:
            refused.append(f"py[{i}]: {message}")
        elif binding is None:
            refused.append(f"py[{i}]: {entry.module} has no object {entry.object}")
        else:
            resolved.append((i, binding))
    return resolved, refused


def binding_key(index: dict[str, PyModule], binding: Binding, spellings: dict[Binding, str]) -> str:
    """The binding's symbolic key, every element spelled under spellings (binding → new spelling; empty on the after
    side) and a local's @k counted over the new spellings: <module>:<name>, <module>:<Class>.<member>,
    <module>:<scope path>#<local>@<k>."""
    path = [
        spellings.get(Binding(binding.module, binding.scope[:i], name), name) for i, name in enumerate(binding.scope)
    ]
    spelled = spellings.get(binding, binding.name)
    if binding.holder < 0:
        return f"{binding.module}:{'.'.join([*path, spelled])}"
    # a binding does not say which of several functions of one path is its own: the first that has its scope is taken,
    # at both sides of a compare, and the names around it are compared with the rest of the statement
    functions = symbol_tables_at(index[binding.module].table, binding.scope)
    scopes = next((s for s in map(binding_scopes, functions) if binding.holder <= len(s)), None)
    if scopes is None:
        raise ValueError(f"no function scope {binding.module}:{'.'.join(binding.scope)}")
    ordinal = 1
    for holder in range(binding.holder):
        names = [s.get_name() for s in scopes[holder].get_symbols() if _binds(scopes[holder], holder, s.get_name())]
        local = Binding(binding.module, binding.scope, "", holder)
        if any(spellings.get(dataclasses.replace(local, name=n), n) == spelled for n in names):
            ordinal += 1
    return f"{binding.module}:{'.'.join(path)}#{spelled}@{ordinal}"


def statement_scope_key(module: PyModule, binding: Binding) -> str:
    """The key of a name bound by a lambda or generator expression outside every def and class: #<name>@<k>, k counted
    over the scopes binding the name in the top-level statement that holds it. Only that statement can read the name, so
    the key needs neither the module nor the statements around it, and a moved statement keeps it. "" where another
    statement shares a line with it: a scope is placed by its line alone, which then names no one statement."""
    scopes = binding_scopes(module.table)
    line = scopes[binding.holder].get_lineno()
    spans = [
        (min([s.lineno, *(d.lineno for d in getattr(s, "decorator_list", []))]), s.end_lineno or s.lineno)
        for s in module.tree.body
    ]
    first, last = next((span for span in spans if span[0] <= line <= span[1]), (0, 0))
    if sum(start <= last and first <= end for start, end in spans) != 1:
        return ""
    ordinal = sum(
        first <= scopes[h].get_lineno() <= last and _binds(scopes[h], h, binding.name)
        for h in range(1, binding.holder + 1)
    )
    return f"#{binding.name}@{ordinal}"


# Every name a module refers to, resolved to its binding, and a module-qualified attribute resolved through its import.


@dataclasses.dataclass(frozen=True, order=True)
class RepoModule:
    """A tracked module (or a package prefix of one) a name is bound to by an import."""

    module: str


@dataclasses.dataclass(frozen=True, order=True)
class Unresolved:
    """A name with no repo binding, kept under its spelling: kind "builtin" (a builtins name the module does not
    bind), "external" (bound by an import of a module outside the repo, or of a name a repo module does not bind),
    "type parameter" (a PEP 695 type parameter) or "unbound" (bound nowhere: __file__, a name no scope binds). source
    is the dotted name an external one's import names, of each import that binds it when several do; two names are
    compared without it."""

    spelling: str
    kind: str
    source: str = dataclasses.field(default="", compare=False)


type Reference = Binding | RepoModule | Unresolved

# The kinds of an Unresolved name bound outside the repo: an attribute of one is not a repo member.
OUTSIDE_KINDS = ("builtin", "external")


@dataclasses.dataclass(frozen=True)
class _Frame:
    """One scope of the walk: its table; the scope path and the table of its owner (the nearest def, class or module;
    a generator expression or lambda belongs to the function, class or module it sits in); and its holder (0 a def's
    own scope, 1… a generator-expression or lambda child scope in binding_scopes order, -1 a class or the module)."""

    table: symtable.SymbolTable
    path: tuple[str, ...]
    owner: symtable.SymbolTable
    holder: int


def _lookup(table: symtable.SymbolTable, name: str) -> symtable.Symbol | None:
    try:
        return table.lookup(name)
    except KeyError:
        return None


# Standard-library modules whose import runs code (prints, opens a browser or IDLE, runs the regression tests, reads
# the working directory's turtle.cfg): a lookup never imports them, nor any __main__ module (unittest.__main__ runs
# discovery and exits).
STDLIB_RUNNING_ON_IMPORT = frozenset({"antigravity", "this", "idlelib", "turtledemo", "test", "turtle"})


def importable_stdlib(dotted: str) -> bool:
    """Whether a lookup may import what a dotted name starts with: a standard-library module, none of
    STDLIB_RUNNING_ON_IMPORT, and no __main__ part. The one list both lookups (members, base classes) read."""
    parts = dotted.split(".")
    return parts[0] in sys.stdlib_module_names and parts[0] not in STDLIB_RUNNING_ON_IMPORT and "__main__" not in parts


def import_isolated(name: str) -> types.ModuleType:
    """importlib.import_module(name) run with the working directory an empty temporary directory and sys.stdout and
    sys.stderr captured, all restored in a finally, so a module that reads its working directory or prints at import
    acts on neither the repo nor the proof's output (one not on STDLIB_RUNNING_ON_IMPORT too). A module
    already imported runs no code, so it is returned as it is."""
    found = sys.modules.get(name)
    if found is not None:
        return found
    home = os.getcwd()
    with (
        tempfile.TemporaryDirectory() as empty,
        contextlib.redirect_stdout(io.StringIO()),
        contextlib.redirect_stderr(io.StringIO()),
    ):
        os.chdir(empty)
        try:
            return importlib.import_module(name)
        finally:
            os.chdir(home)


def is_repo_module(index: dict[str, PyModule], name: str) -> bool:
    return name in index or any(m.startswith(name + ".") for m in index)


class _ReferenceWalk:
    """One module's tree walked in step with its symbol table: each def, class, lambda and generator expression
    matched to its child table by (name, line) in source order; decorators, defaults, base classes and a generator's
    first iterable visited in the enclosing scope; annotations (evaluated lazily in annotation scopes under 3.15)
    resolved from the scope they are written in."""

    def __init__(self, index: dict[str, PyModule], module: PyModule) -> None:
        self.index = index
        self.module = module
        self.top = _Frame(module.table, (), module.table, -1)
        self.names: list[tuple[ast.Name, tuple[_Frame, ...], bool]] = []
        self.attributes: list[ast.Attribute] = []
        self.imports: dict[tuple[int, str], list[Reference]] = {}
        self.matched: set[int] = set()
        self.holders: dict[int, dict[int, int]] = {}
        self.early: dict[ast.Name, bool] = {}  # rename_ownnames.class_reads of every class
        self.unseen: set[ast.Name] = set()  # what a class body's comprehensions read past the class
        self.either: dict[ast.expr, Reference] = {}  # a read of a class's name -> the module's, which it may be too
        self.read_in: list[tuple[_Frame, str]] = []  # the scope, or both, whose binding the last name resolved is
        self.passed_on: dict[tuple[tuple[str, ...], str], list[Reference]] = {}  # see _Names
        self.in_class: dict[ast.stmt, list[Reference]] = {}

    def walk(self, node: ast.AST, frames: tuple[_Frame, ...]) -> None:
        match node:
            case ast.FunctionDef() | ast.AsyncFunctionDef():
                self._function(node, frames)
            case ast.ClassDef():
                self._class(node, frames)
            case ast.Lambda():
                self._signature(node.args, frames)
                frame = self._child_frame(node, "<lambda>", frames)
                self.walk(node.body, (*frames, frame))
            case ast.GeneratorExp():
                self.walk(node.generators[0].iter, frames)
                frame = self._child_frame(node, "<genexpr>", frames)
                inner = (*frames, frame)
                first = node.generators[0]
                for part in (node.elt, first.target, *first.ifs, *node.generators[1:]):
                    self.walk(part, inner)
            case ast.AnnAssign():
                self.walk(node.target, frames)
                self._annotation(node.annotation, frames)
                if node.value is not None:
                    self.walk(node.value, frames)
            case ast.TypeAlias():
                self.walk(node.name, frames)
                self._annotation(node.value, self._type_parameters(node, frames))
            case ast.Import() | ast.ImportFrom():
                self._import(node, frames[-1])
            case ast.Name():
                self.names.append((node, frames, False))
            case ast.Attribute():
                self.attributes.append(node)
                self.walk(node.value, frames)
            case _:
                for child in ast.iter_child_nodes(node):
                    self.walk(child, frames)

    def _function(self, node: ast.FunctionDef | ast.AsyncFunctionDef, frames: tuple[_Frame, ...]) -> None:
        for decorator in node.decorator_list:
            self.walk(decorator, frames)
        self._signature(node.args, frames)
        frames = self._type_parameters(node, frames)
        arguments = node.args
        for argument in (*arguments.posonlyargs, *arguments.args, arguments.vararg, *arguments.kwonlyargs):
            if argument is not None and argument.annotation is not None:
                self._annotation(argument.annotation, frames)
        if arguments.kwarg is not None and arguments.kwarg.annotation is not None:
            self._annotation(arguments.kwarg.annotation, frames)
        if node.returns is not None:
            self._annotation(node.returns, frames)
        table = self._child(frames[-1].table, node.name, node.lineno, symtable.SymbolTableType.FUNCTION)
        frame = _Frame(table, (*frames[-1].path, node.name), table, 0)
        for statement in node.body:
            self.walk(statement, (*frames, frame))

    def _class(self, node: ast.ClassDef, frames: tuple[_Frame, ...]) -> None:
        for decorator in node.decorator_list:
            self.walk(decorator, frames)
        inner = self._type_parameters(node, frames)
        for part in (*node.bases, *(argument.value for argument in node.keywords)):
            # a generic class's bases are read in its type-parameter scope, an annotation scope
            if inner is frames:
                self.walk(part, frames)
            else:
                self._annotation(part, inner)
        frames = inner
        table = self._child(frames[-1].table, node.name, node.lineno, symtable.SymbolTableType.CLASS)
        frame = _Frame(table, (*frames[-1].path, node.name), table, -1)
        self.early.update(rename_ownnames.class_reads(node))
        for comprehension in _class_scope_comprehensions(node):
            self.unseen.update(n for n in _inner_reads(comprehension, frozenset()) if isinstance(n, ast.Name))
        for statement in node.body:
            self.walk(statement, (*frames, frame))

    def _type_parameters(
        self, node: ast.FunctionDef | ast.AsyncFunctionDef | ast.ClassDef | ast.TypeAlias, frames: tuple[_Frame, ...]
    ) -> tuple[_Frame, ...]:
        """A generic def, class or type alias (PEP 695): its type-parameter scope, which holds the def's, class's or
        alias's table and encloses its annotations, bases, value and body; each type parameter's bound, constraints
        and default are read there as annotations."""
        if not node.type_params:
            return frames
        parent = frames[-1]
        name = node.name.id if isinstance(node, ast.TypeAlias) else node.name
        table = self._child(parent.table, name, node.lineno, symtable.SymbolTableType.TYPE_PARAMETERS)
        frames = (*frames, _Frame(table, parent.path, parent.owner, -1))
        for parameter in node.type_params:
            bound = parameter.bound if isinstance(parameter, ast.TypeVar) else None
            for part in (bound, parameter.default_value):
                if part is not None:
                    self._annotation(part, frames)
        return frames

    def _signature(self, arguments: ast.arguments, frames: tuple[_Frame, ...]) -> None:
        for default in (*arguments.defaults, *arguments.kw_defaults):
            if default is not None:
                self.walk(default, frames)

    def _annotation(self, node: ast.expr, frames: tuple[_Frame, ...]) -> None:
        for part in ast.walk(node):
            if isinstance(part, ast.Name):
                self.names.append((part, frames, True))
            elif isinstance(part, ast.Attribute):
                self.attributes.append(part)

    def _child(
        self, table: symtable.SymbolTable, name: str, line: int, kind: symtable.SymbolTableType
    ) -> symtable.SymbolTable:
        """The first child table not yet matched that the node declares: its name, line and kind."""
        for child in table.get_children():
            if (
                child.get_id() not in self.matched
                and child.get_name() == name
                and child.get_lineno() == line
                and child.get_type() == kind
            ):
                self.matched.add(child.get_id())
                return child
        raise ValueError(f"{self.module.path}:{line}: no symbol table for {name}")

    def _child_frame(self, node: ast.expr, name: str, frames: tuple[_Frame, ...]) -> _Frame:
        parent = frames[-1]
        table = self._child(parent.table, name, node.lineno, symtable.SymbolTableType.FUNCTION)
        holders = self.holders.get(parent.owner.get_id())
        if holders is None:
            holders = {scope.get_id(): h for h, scope in enumerate(binding_scopes(parent.owner))}
            self.holders[parent.owner.get_id()] = holders
        return _Frame(table, parent.path, parent.owner, holders[table.get_id()])

    def _import(self, node: ast.Import | ast.ImportFrom, frame: _Frame) -> None:
        for alias in node.names:
            if alias.name == "*":
                continue
            if isinstance(node, ast.Import):
                bound = alias.asname or alias.name.partition(".")[0]
                target = alias.name if alias.asname else bound
                reference: Reference = (
                    RepoModule(target) if is_repo_module(self.index, target) else Unresolved(bound, "external", target)
                )
            else:
                bound = alias.asname or alias.name
                reference = self._from_import(node, alias.name, bound)
            self.imports.setdefault((frame.table.get_id(), bound), []).append(reference)
            if frame.holder < 0:
                self.passed_on.setdefault((frame.path, bound), []).append(reference)
            if frame.table.get_type() == symtable.SymbolTableType.CLASS:
                self.in_class.setdefault(node, []).append(reference)

    def _from_import(self, node: ast.ImportFrom, name: str, bound: str) -> Reference:
        base = node.module or ""
        if node.level:
            package = self.module.module.split(".")
            if not self.module.path.endswith("/__init__.py"):
                package = package[:-1]
            package = package[: len(package) - node.level + 1]
            base = ".".join([*package, base] if base else package)
        if f"{base}.{name}" in self.index:
            return RepoModule(f"{base}.{name}")
        source = self.index.get(base)
        if source is not None and resolve_scope_path(source, (name,)) is not None:
            return Binding(base, (), name)
        return Unresolved(bound, "external", f"{base}.{name}")

    def resolve(self, node: ast.Name, frames: tuple[_Frame, ...], annotation: bool) -> Reference:
        frame, name = frames[-1], node.id
        self.read_in = []
        symbol = _lookup(frame.table, name)
        kind = frame.table.get_type()
        if annotation or kind == symtable.SymbolTableType.TYPE_PARAMETERS:
            return self._annotation_scope(frames, node)
        if symbol is None or kind == symtable.SymbolTableType.MODULE:
            return self._global(name)
        if kind == symtable.SymbolTableType.CLASS:
            if symbol.is_local():
                return self._class_scope(frames, node)
        elif symbol.is_parameter() or symbol.is_local():
            return self._bound(frame, name)
        if symbol.is_free() or symbol.is_nonlocal():
            return self._enclosing(frames[:-1], name)
        return self._global(name)

    def _class_scope(self, frames: tuple[_Frame, ...], node: ast.Name) -> Reference:
        """A name a class body reads that the class binds: the module's where the class has not bound it yet, past the
        functions around it; both where it may have; and what the scopes around see where a comprehension reads it."""
        if node in self.unseen:
            return self._enclosing(frames[:-1], node.id)
        if self.early.get(node):
            return self._global(node.id)
        if node in self.early:
            self.either[node] = self._global(node.id)
        return self._bound(frames[-1], node.id)

    def _annotation_scope(self, frames: tuple[_Frame, ...], node: ast.Name) -> Reference:
        """A name an annotation scope reads (an annotation, a type alias's value, a type parameter's bound, constraints
        or default, a generic class's bases): its own type parameters, then the namespace of the class it is written
        in, then the enclosing functions, then the module (PEP 695)."""
        k, name = len(frames), node.id
        while frames[k - 1].table.get_type() == symtable.SymbolTableType.TYPE_PARAMETERS:
            symbol = _lookup(frames[k - 1].table, name)
            if symbol is not None and symbol.is_local():
                return Unresolved(name, "type parameter")
            k -= 1
        frame = frames[k - 1]
        symbol = _lookup(frame.table, name)
        if frame.table.get_type() == symtable.SymbolTableType.CLASS and symbol is not None and symbol.is_local():
            return self._class_scope(frames[:k], node)
        return self._enclosing(frames[:k], name)

    def _enclosing(self, frames: tuple[_Frame, ...], name: str) -> Reference:
        """The nearest enclosing function scope that binds name; class scopes do not enclose."""
        for frame in reversed(frames):
            kind = frame.table.get_type()
            if kind == symtable.SymbolTableType.MODULE:
                break
            symbol = _lookup(frame.table, name)
            if kind == symtable.SymbolTableType.TYPE_PARAMETERS and symbol is not None and symbol.is_local():
                return Unresolved(name, "type parameter")
            if kind != symtable.SymbolTableType.FUNCTION or symbol is None:
                continue
            if symbol.is_parameter() or symbol.is_local():
                return self._bound(frame, name)
        return self._global(name)

    def _global(self, name: str) -> Reference:
        symbol = _lookup(self.module.table, name)
        if symbol is not None and (
            symbol.is_local() or symbol.is_assigned() or symbol.is_imported() or symbol.is_declared_global()
        ):
            return self._bound(self.top, name)
        if hasattr(builtins, name):
            return Unresolved(name, "builtin")
        return Unresolved(name, "unbound")

    def _bound(self, frame: _Frame, name: str) -> Reference:
        """The binding name has in frame's scope: the import's target when one import binds it there."""
        self.read_in.append((frame, name))
        targets = self.imports.get((frame.table.get_id(), name), [])
        if targets and all(t == targets[0] for t in targets):
            if isinstance(targets[0], Unresolved):
                sources = dict.fromkeys(t.source for t in targets if isinstance(t, Unresolved))
                return dataclasses.replace(targets[0], source=" or ".join(sources))
            return targets[0]
        return self._own(frame, name)

    def _own(self, frame: _Frame, name: str) -> Binding:
        is_object = frame.holder < 0 or (frame.holder == 0 and bool(named_children(frame.table, name)))
        return Binding(self.module.module, frame.path, name, -1 if is_object else frame.holder)

    def every(self) -> list[Reference]:
        """What the last name resolved may denote: all that its scope binds it to, by each import and by any other
        statement, since which of them ran last is not followed."""
        found: list[Reference] = []
        for frame, name in self.read_in:
            targets = self.imports.get((frame.table.get_id(), name), [])
            symbol = _lookup(frame.table, name)
            found += targets
            if not targets or (symbol is not None and symbol.is_assigned()):
                found.append(self._own(frame, name))
        return found


@dataclasses.dataclass(frozen=True)
class _Names:
    """One module's names resolved: every ast.Name with what it denotes (found), the module's name where a class body
    reads one of its own that it may not have bound yet (either), and all it may denote where its scope binds it more
    than once (every); what the imports of the module and of its classes bring, by the scope's path and the name
    (passed_on) and, of a class body, by the statement (in_class); and every ast.Attribute, in walk order."""

    found: dict[ast.expr, Reference]
    either: dict[ast.expr, Reference]
    every: dict[ast.expr, list[Reference]]
    passed_on: dict[tuple[tuple[str, ...], str], list[Reference]]
    in_class: dict[ast.stmt, list[Reference]]
    attributes: list[ast.Attribute]


def _name_references(index: dict[str, PyModule], module: str) -> _Names:
    walker = _ReferenceWalk(index, index[module])
    for statement in walker.module.tree.body:
        walker.walk(statement, (walker.top,))
    found: dict[ast.expr, Reference] = {}
    every: dict[ast.expr, list[Reference]] = {}
    for node, frames, annotation in walker.names:
        found[node] = walker.resolve(node, frames, annotation)
        if (several := walker.every()) and several != [found[node]]:
            every[node] = several
    return _Names(found, walker.either, every, walker.passed_on, walker.in_class, walker.attributes)


# The expressions that open a scope of their own, or (a comprehension, inlined) bind names, where the walk would read
# their names under the wrong rules: inside an annotation scope a body does not see the class namespace the scope sees,
# and a lambda's parameters are no ast.Name.
SCOPE_FORMS: dict[type[ast.expr], str] = {
    ast.Lambda: "a lambda",
    ast.GeneratorExp: "a generator expression",
    ast.ListComp: "a list comprehension",
    ast.SetComp: "a set comprehension",
    ast.DictComp: "a dict comprehension",
}
type Comprehension = ast.ListComp | ast.SetComp | ast.DictComp


def scope_form_refusals(index: dict[str, PyModule]) -> list[str]:
    """Every place where a name is read under scope rules the walk does not follow - a lambda, generator expression
    or comprehension in an annotation scope; in a class body's comprehension, a name its class binds or a lambda or
    generator expression reading a name the comprehension binds. A py map over a tree holding one is refused, naming
    the place."""
    refused: list[str] = []
    for name in sorted(index):
        module = index[name]
        for part in _annotation_scope_parts(module.tree):
            refused += [
                f"py: {SCOPE_FORMS[type(node)]} in an annotation scope at {module.path}:{node.lineno}; the proof does "
                "not resolve its names"
                for node in ast.walk(part)
                if type(node) in SCOPE_FORMS
            ]
        refused += _class_comprehension_refusals(module)
    return refused


def _annotation_scope_parts(tree: ast.Module) -> list[ast.expr]:
    """Every expression the module evaluates in an annotation scope (PEP 649, PEP 695): annotations, type aliases'
    values, type parameters' bounds, constraints and defaults, and a generic class's bases and keywords."""
    parts: list[ast.expr | None] = []
    for node in ast.walk(tree):
        match node:
            case ast.arg() | ast.AnnAssign():
                parts.append(node.annotation)
            case ast.FunctionDef() | ast.AsyncFunctionDef():
                parts.append(node.returns)
            case ast.TypeAlias():
                parts.append(node.value)
            case ast.TypeVar():
                parts += [node.bound, node.default_value]
            case ast.ParamSpec() | ast.TypeVarTuple():
                parts.append(node.default_value)
            case ast.ClassDef(type_params=[_, *_]):
                parts += [*node.bases, *(argument.value for argument in node.keywords)]
    return [part for part in parts if part is not None]


def _class_comprehension_refusals(module: PyModule) -> list[str]:
    """A list, set or dict comprehension in a class body is inlined (PEP 709), so the symbol table merges its names
    into the class's; yet outside its first iterable it does not see the class's names, and the walk reads them from
    the class. Refused where that reading differs from Python's."""
    tables: dict[tuple[str, int], symtable.SymbolTable] = {}
    pending = [module.table]
    while pending:
        table = pending.pop()
        if table.get_type() == symtable.SymbolTableType.CLASS:
            tables[(table.get_name(), table.get_lineno())] = table
        pending += table.get_children()
    refused: list[str] = []
    for node in ast.walk(module.tree):
        if not isinstance(node, ast.ClassDef):
            continue
        table = tables[(node.name, node.lineno)]
        for comprehension in _class_scope_comprehensions(node):
            for read in _inner_reads(comprehension, frozenset()):
                if not isinstance(read, ast.Name):
                    refused.append(
                        f"py: {SCOPE_FORMS[type(read)]} in a comprehension in a class body at {module.path}:"
                        f"{read.lineno} reads a name the comprehension binds; the proof does not resolve it"
                    )
                elif (symbol := _lookup(table, read.id)) is not None and symbol.is_local():
                    refused.append(
                        f'py: a comprehension in a class body at {module.path}:{read.lineno} reads "{read.id}", a name '
                        "its class binds, which it does not see; the proof does not resolve it"
                    )
    return refused


def _class_scope_comprehensions(node: ast.ClassDef) -> list[Comprehension]:
    """The comprehensions the class body evaluates in its own scope: not inside a def, lambda or generator expression
    (each a scope of its own; their defaults and a generator's first iterable are the class's), a nested class's body,
    or an annotation scope."""
    found: list[Comprehension] = []
    pending: list[ast.AST] = list(node.body)
    while pending:
        part = pending.pop()
        match part:
            case ast.FunctionDef() | ast.AsyncFunctionDef() | ast.Lambda():
                decorators = [] if isinstance(part, ast.Lambda) else part.decorator_list
                pending += [*decorators, *part.args.defaults, *(d for d in part.args.kw_defaults if d is not None)]
            case ast.ClassDef():
                pending += part.decorator_list
                if not part.type_params:
                    pending += [*part.bases, *part.keywords]
            case ast.GeneratorExp():
                pending.append(part.generators[0].iter)
            case ast.ListComp() | ast.SetComp() | ast.DictComp():
                found.append(part)
                pending.append(part.generators[0].iter)
            case ast.AnnAssign():
                pending += [part.target, *([part.value] if part.value is not None else [])]
            case ast.TypeAlias():
                pending.append(part.name)
            case _:
                pending += ast.iter_child_nodes(part)
    return found


def _inner_reads(node: Comprehension, outer: frozenset[str]) -> list[ast.Name | ast.Lambda | ast.GeneratorExp]:
    """What a class-body comprehension reads outside its first iterable: each name its targets (and outer's) do not
    bind, and each lambda or generator expression whose own scope spells a name they bind. What such a scope's
    parent evaluates - a lambda's defaults, a generator expression's first iterable - and a nested comprehension
    (inlined) are read in the comprehension's scope: here, a nested comprehension's own parts with its targets
    added."""
    bound = outer | {n.id for g in node.generators for n in ast.walk(g.target) if isinstance(n, ast.Name)}
    own: list[ast.AST] = [node.key, node.value] if isinstance(node, ast.DictComp) else [node.elt]
    own += [part for g in node.generators for part in (g.target, *g.ifs)]
    own += [g.iter for g in node.generators[1:]]
    found: list[ast.Name | ast.Lambda | ast.GeneratorExp] = []
    while own:
        part = own.pop()
        match part:
            case ast.Name(ctx=ast.Load()) if part.id not in bound:
                found.append(part)
            case ast.Lambda():
                own += [*part.args.defaults, *(d for d in part.args.kw_defaults if d is not None)]
                if _spells(part.body, bound):
                    found.append(part)
            case ast.GeneratorExp():
                first = part.generators[0]
                own.append(first.iter)
                inner = [part.elt, first.target, *first.ifs, *part.generators[1:]]
                if any(_spells(p, bound) for p in inner):
                    found.append(part)
            case ast.ListComp() | ast.SetComp() | ast.DictComp():
                own.append(part.generators[0].iter)
                found += _inner_reads(part, bound)
            case _:
                own += ast.iter_child_nodes(part)
    return found


def _spells(node: ast.AST, names: frozenset[str]) -> bool:
    return any(isinstance(n, ast.Name) and n.id in names for n in ast.walk(node))


def class_node(tree: ast.Module, path: tuple[str, ...]) -> ast.ClassDef | None:
    """The class statement at a scope path (through defs and classes); the first one when a name is declared more
    than once in a body."""
    body: list[ast.stmt] = tree.body
    found: ast.stmt | None = None
    for name in path:
        found = next(
            (
                s
                for s in body
                if isinstance(s, (ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)) and s.name == name
            ),
            None,
        )
        if found is None:
            return None
        body = found.body
    return found if isinstance(found, ast.ClassDef) else None


def made_by(cls: ast.ClassDef, maker: str) -> list[ast.expr]:
    """What a class body makes a method of by a call of classmethod, staticmethod or property (`made =
    classmethod(made)`), which is what the decorator writes."""
    values = [s.value for s in cls.body if isinstance(s, (ast.Assign, ast.AnnAssign)) and s.value is not None]
    return [
        call.args[0]
        for value in values
        for call in ast.walk(value)
        if isinstance(call, ast.Call) and isinstance(call.func, ast.Name) and call.func.id == maker and call.args
    ]


def is_static(cls: ast.ClassDef, method: ast.FunctionDef | ast.AsyncFunctionDef) -> bool:
    """Whether a method of a class is, or is made into, a static one: its first parameter is what a caller gives it."""
    pairs = [(d, "staticmethod") for d in method.decorator_list]
    pairs += [(given, method.name) for given in made_by(cls, "staticmethod")]
    return any(isinstance(node, ast.Name) and node.id == name for node, name in pairs)


class Hierarchy:
    """Every repo class's repo bases and method resolution order, each module's names resolved once. A
    class is named by its Binding (the scope that binds it and its name)."""

    def __init__(self, index: dict[str, PyModule]) -> None:
        self.index = index
        self._names: dict[str, _Names] = {}
        self._mro: dict[Binding, tuple[Binding, ...]] = {}

    def resolved(self, module: str) -> _Names:
        if module not in self._names:
            self._names[module] = _name_references(self.index, module)
        return self._names[module]

    def names(self, module: str) -> dict[ast.expr, Reference]:
        return self.resolved(module).found

    def either(self, module: str) -> dict[ast.expr, Reference]:
        """The names a class body reads that may be the module's as well as the class's, each with the module's."""
        return self.resolved(module).either

    def denoted(self, module: str, node: ast.AST, reference: Reference | None) -> list[Reference]:
        """All that a name, an attribute or a class body's import statement may denote, reference what it resolves to:
        a name that a module or a class only imports is followed to what the import brings, through any number of
        modules."""
        names = self.resolved(module)
        pending = [*names.every.get(node, [reference] if reference is not None else []), *names.in_class.get(node, [])]
        found: dict[Reference, None] = {}
        while pending:
            one = pending.pop(0)
            if one not in found:
                found[one] = None
                if isinstance(one, Binding) and one.holder < 0 and one.module in self.index:
                    pending += self.resolved(one.module).passed_on.get((one.scope, one.name), [])
        return list(found)

    def is_class(self, reference: Reference | None) -> bool:
        if not isinstance(reference, Binding) or reference.holder >= 0 or reference.module not in self.index:
            return False
        table = symbol_table_at(self.index[reference.module].table, (*reference.scope, reference.name))
        return table is not None and table.get_type() == symtable.SymbolTableType.CLASS

    def node(self, cls: Binding) -> ast.ClassDef | None:
        return class_node(self.index[cls.module].tree, (*cls.scope, cls.name))

    def bases(self, cls: Binding) -> tuple[Binding, ...]:
        """The class's bases that are repo classes, in order; a base outside the repo is skipped."""
        node = self.node(cls)
        if node is None:
            return ()
        found = (self.base_class(cls.module, base) for base in node.bases)
        return tuple(b for b in found if b is not None)

    def base_class(self, module: str, base: ast.expr) -> Binding | None:
        """The repo class a base expression of a class in module names, through the re-exports of a name a module
        binds by its own from-import (to a fixed point); None for anything else."""
        names = self.names(module)
        reference = names.get(base)
        if reference is None and isinstance(base, ast.Attribute):
            reference = self._module_attribute(base, names)
        seen: set[Binding] = set()
        while isinstance(reference, Binding) and not self.is_class(reference) and reference not in seen:
            seen.add(reference)
            reference = self._reexported(reference)
        return reference if isinstance(reference, Binding) and self.is_class(reference) else None

    def _reexported(self, name: Binding) -> Reference | None:
        """What a module-level name refers to when its module binds it only by top-level from-imports of one target
        (no assignment, def, class or plain import binds it)."""
        if name.scope or name.holder >= 0 or name.module not in self.index:
            return None
        module = self.index[name.module]
        symbol = _lookup(module.table, name.name)
        if symbol is None or symbol.is_assigned() or named_children(module.table, name.name):
            return None
        walker = _ReferenceWalk(self.index, module)
        targets: list[Reference] = []
        for statement in module.tree.body:
            if not isinstance(statement, (ast.Import, ast.ImportFrom)):
                continue
            for alias in statement.names:
                bound = alias.asname or alias.name.partition(".")[0]
                if bound != name.name:
                    continue
                if isinstance(statement, ast.Import):
                    return None
                targets.append(walker._from_import(statement, alias.name, bound))
        return targets[0] if targets and all(t == targets[0] for t in targets) else None

    def _module_attribute(self, node: ast.Attribute, names: dict[ast.expr, Reference]) -> Reference | None:
        value = names.get(node.value)
        if (
            isinstance(value, RepoModule)
            and value.module in self.index
            and resolve_scope_path(self.index[value.module], (node.attr,)) is not None
        ):
            return Binding(value.module, (), node.attr)
        return None

    def mro(self, cls: Binding) -> tuple[Binding, ...]:
        """The class, then its repo bases in C3 order (depth first, left to right, when C3 has no answer)."""
        cached = self._mro.get(cls)
        if cached is not None:
            return cached
        self._mro[cls] = (cls,)  # a cycle stops here
        chains = [list(self.mro(b)) for b in self.bases(cls)]
        chains.append(list(self.bases(cls)))
        order = [cls]
        while any(chains):
            head = next((c[0] for c in chains if c and not any(c[0] in d[1:] for d in chains)), None)
            if head is None:
                order.extend(b for c in chains for b in c if b not in order)
                break
            order.append(head)
            chains = [[b for b in c if b != head] for c in chains]
        result = tuple(dict.fromkeys(order))
        self._mro[cls] = result
        return result

    def defines(self, cls: Binding, name: str) -> bool:
        """Whether the class defines name: a def, a class-body assignment or annotation, or self.name = … in one of its
        methods."""
        path = (*cls.scope, cls.name)
        table = symbol_table_at(self.index[cls.module].table, path)
        return table is not None and _is_member(table, self.index[cls.module], path, name)

    def lookup(self, cls: Binding, name: str) -> Binding | None:
        """C.name through C's MRO: the member of the first class that defines it."""
        for owner in self.mro(cls):
            if self.defines(owner, name):
                return Binding(owner.module, (*owner.scope, owner.name), name)
        return None

    def receiver_class(self, reference: Reference | None) -> Binding | None:
        """The class whose method's first parameter (self or cls, not of a staticmethod) the reference is."""
        if not isinstance(reference, Binding) or reference.holder != 0 or len(reference.scope) < 1:
            return None
        cls = Binding(reference.module, reference.scope[:-2], reference.scope[-2]) if len(reference.scope) > 1 else None
        if cls is None or not self.is_class(cls):
            return None
        node = self.node(cls)
        method = reference.scope[-1]
        for statement in node.body if node is not None else []:
            if not isinstance(statement, (ast.FunctionDef, ast.AsyncFunctionDef)) or statement.name != method:
                continue
            parameters = [*statement.args.posonlyargs, *statement.args.args]
            if not is_static(node, statement) and parameters and parameters[0].arg == reference.name:
                return cls
        return None


def references(
    index: dict[str, PyModule], module: str, hierarchy: Hierarchy | None = None
) -> dict[ast.expr, Reference]:
    """Every ast.Name of the module (load, store and delete) mapped to what it denotes: a Binding (a module-level name,
    a class member, a nested def or class, or a parameter or local of a function with its holder), a RepoModule (a
    name an import binds to a tracked module) or an Unresolved name. Every ast.Attribute X.attr: X a repo
    module M → M:attr when M binds attr at module level, RepoModule(M.attr) when that is a repo module (or a package
    prefix of one), absent otherwise; X a repo class C, or self/cls (the first parameter of a method of C) → the
    member of the first class in C's MRO that defines attr; X a name bound outside the repo (a builtin, an external
    import) or an absent attribute → absent (an object outside the repo, not a repo member); anything else
    Unresolved(attr, "attribute")."""
    hierarchy = hierarchy or Hierarchy(index)
    found = dict(hierarchy.names(module))
    done: set[int] = set()

    def attribute(node: ast.Attribute) -> Reference | None:
        if id(node) in done:
            return found.get(node)
        done.add(id(node))
        value = attribute(node.value) if isinstance(node.value, ast.Attribute) else found.get(node.value)
        reference: Reference | None
        if isinstance(value, RepoModule):
            dotted = f"{value.module}.{node.attr}"
            if value.module in index and resolve_scope_path(index[value.module], (node.attr,)) is not None:
                reference = Binding(value.module, (), node.attr)
            elif is_repo_module(index, dotted):
                reference = RepoModule(dotted)
            else:
                reference = None
        elif (isinstance(node.value, ast.Attribute) and value is None) or (
            isinstance(node.value, ast.Name) and isinstance(value, Unresolved) and value.kind in OUTSIDE_KINDS
        ):
            reference = None
        else:
            cls = value if hierarchy.is_class(value) else hierarchy.receiver_class(value)
            member = hierarchy.lookup(cls, node.attr) if isinstance(cls, Binding) else None
            reference = member or Unresolved(node.attr, "attribute")
        if reference is not None:
            found[node] = reference
        return reference

    for node in hierarchy.resolved(module).attributes:
        attribute(node)
    return found


# A rename reached through a module that imports the object again: `from a import old` in b makes b.old a
# name of b's own, which a correct rename spells b.new. Its spelling follows the object's only where b's module scope
# binds the name by that import alone and the new spelling is free there; anything else keeps its own name.


def _module_scope(tree: ast.Module) -> list[ast.AST]:
    """Every node of the module's own scope: what no def, class or lambda body holds (a def or class itself is in)."""
    found: list[ast.AST] = []
    pending: list[ast.AST] = list(tree.body)
    while pending:
        node = pending.pop()
        found.append(node)
        if not isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef, ast.Lambda)):
            pending.extend(ast.iter_child_nodes(node))
    return found


def _names_bound(module: PyModule) -> set[str]:
    """Every name the module's scope may bind: its own statements' and the names a function declares global."""
    names = {name for node in ast.walk(module.tree) if isinstance(node, ast.Global) for name in node.names}
    for symbol in module.table.get_symbols():
        if symbol.is_assigned() or symbol.is_imported() or named_children(module.table, symbol.get_name()):
            names.add(symbol.get_name())
    return names


def reimport_targets(index: dict[str, PyModule], module: PyModule) -> dict[str, Binding]:
    """The names the module's scope binds only by importing one repo object (under any name): no star import,
    assignment, def, class, global declaration or submodule of the name."""
    targets: dict[str, set[Binding | None]] = {}
    for node in _module_scope(module.tree):
        if not isinstance(node, (ast.Import, ast.ImportFrom)):
            continue
        for alias in node.names:
            if alias.name == "*":
                return {}
            bound = alias.asname or (alias.name.partition(".")[0] if isinstance(node, ast.Import) else alias.name)
            target: Binding | None = None
            if isinstance(node, ast.ImportFrom) and not node.level and node.module in index:
                target = Binding(node.module, (), alias.name)
            targets.setdefault(bound, set()).add(target)
    declared = {name for node in ast.walk(module.tree) if isinstance(node, ast.Global) for name in node.names}
    found: dict[str, Binding] = {}
    for name, bound_to in targets.items():
        (target, *others) = bound_to
        symbol = _lookup(module.table, name)
        own = symbol is None or symbol.is_assigned() or bool(named_children(module.table, name)) or name in declared
        if target is not None and not others and not own and not is_repo_module(index, f"{module.module}.{name}"):
            found[name] = target
    return found


def reimported_spellings(index: dict[str, PyModule], spellings: dict[Binding, str]) -> dict[Binding, str]:
    """Every module's re-imported name whose object the map renames, through any number of modules, with its new
    spelling; a name is left out where its module would then bind two names of one spelling."""
    reimports = {name: reimport_targets(index, module) for name, module in sorted(index.items())}
    blocked: set[Binding] = set()
    while True:
        found: dict[Binding, str] = {}
        grown = True
        while grown:
            grown = False
            for module, names in reimports.items():
                for name, target in names.items():
                    own = Binding(module, (), name)
                    to = spellings.get(target) or found.get(target)
                    if to and name == target.name and own not in found and own not in blocked:
                        found[own] = to
                        grown = True
        taken = {
            own
            for own, to in found.items()
            if is_repo_module(index, f"{own.module}.{to}")
            or spelled_again(index[own.module], own, to, {**spellings, **found})
        }
        if not taken:
            return found
        blocked |= taken


def spelled_again(module: PyModule, own: Binding, to: str, spellings: dict[Binding, str]) -> bool:
    """Whether another name of the module's scope is spelled to, under the map."""
    others = _names_bound(module) - {own.name}
    return any(spellings.get(Binding(module.module, (), name), name) == to for name in others)
