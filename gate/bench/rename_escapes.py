"""The Python proof's escapes (S1.1c-12 design note v4 §3.5, P-PARAM and P-FORMS): a parameter rename refused where
its function, bound method or class can be called through a value no name types, and a member rename refused while the
tree builds attributes or members at run time in a form the proof cannot read. Standard library only."""

import ast
import builtins
import dataclasses
import enum

from gate.bench import rename_members, renamecheck

# The builtin decorators that leave a function's keywords and its callers as they are.
TYPED_DECORATORS = ("classmethod", "staticmethod")

# The functions that build a class whose names no rule reads. Each function here is spelled as a string: a tracked
# module that names one as a value is itself an unread form.
UNREAD_BUILDERS = ("dataclasses.make_dataclass", "types.new_class")

# The functions that build a class from names given as data.
READ_BUILDERS = ("collections.namedtuple", "typing.NamedTuple")

# The functions called out of sight when used as a value.
BUILDER_FUNCTIONS = (*READ_BUILDERS, *UNREAD_BUILDERS)


def outside_object(repo: rename_members._Repo, module: str, node: ast.expr) -> object | None:
    """The builtin or standard-library object a name or dotted name denotes through the module's imports, or None."""
    if not isinstance(node, (ast.Name, ast.Attribute)):
        return None
    reference = repo.references[module].get(node)
    if isinstance(node, ast.Name) and isinstance(reference, renamecheck.Unresolved) and reference.kind == "builtin":
        return getattr(builtins, node.id, None)
    parent, _, name = (rename_members._qualified(node, repo.imports[module]) or "").rpartition(".")
    if not parent:
        return None
    return getattr(rename_members._stdlib_module(parent), name, None)


def _defined_name(found: object) -> str:
    """The <module>.<qualified name> an object was defined under, whatever name reaches it; "" for none."""
    if found is None:
        return ""
    return f"{getattr(found, '__module__', '')}.{getattr(found, '__qualname__', '')}"


def repo_class(repo: rename_members._Repo, module: str, node: ast.expr) -> renamecheck.Binding | None:
    """The repo class a name or dotted name denotes, through re-exports, or None."""
    reference = repo.references[module].get(node)
    if isinstance(reference, renamecheck.Binding) and repo.hierarchy.is_class(reference):
        return reference
    if not isinstance(node, (ast.Name, ast.Attribute)):
        return None
    return repo.hierarchy.base_class(module, node)


def builds_class(repo: rename_members._Repo, module: str, callee: ast.expr) -> tuple[str, bool]:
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


def unread_forms(repo: rename_members._Repo) -> list[tuple[str, rename_members._Site]]:
    """P-FORMS: every call that builds a class's attributes or members in a form _built_names does not read, and every
    builder function used as a value."""
    found: list[tuple[str, rename_members._Site]] = []
    for module in sorted(repo.index):
        for call in repo.calls[module]:
            if _is_unread(repo, module, call):
                found.append((f"{ast.unparse(call.func)}(…)", repo.site(module, call)))
        for node in _value_uses(repo.index[module].tree):
            if _defined_name(outside_object(repo, module, node)) in BUILDER_FUNCTIONS and id(node) not in repo.callees:
                found.append((f"{ast.unparse(node)} used as a value", repo.site(module, node)))
    return sorted(found, key=lambda f: (f[1].path, f[1].line, f[0]))


def _is_unread(repo: rename_members._Repo, module: str, call: ast.Call) -> bool:
    if _defined_name(outside_object(repo, module, call.func)) in UNREAD_BUILDERS:
        return True
    builder, is_repo = builds_class(repo, module, call.func)
    if not builder:
        return False
    starred = any(isinstance(a, ast.Starred) for a in call.args) or any(k.arg is None for k in call.keywords)
    names = rename_members._names_argument(call, builder)
    if builder == "Enum" and is_repo:
        return starred or names is not None
    return starred or (names is not None and not _is_literal(names))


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


def parameter_escapes(
    repo: rename_members._Repo, function: renamecheck.Binding, spelling: str
) -> list[tuple[str, rename_members._Site]]:
    """P-PARAM: the shapes through which a keyword may reach the function unseen: its decorator, its bound method used
    as a value, its class used as a value (for __init__ and __new__)."""
    found: list[tuple[str, rename_members._Site]] = []
    for decorator in [d for definition in _function_nodes(repo, function) for d in definition.decorator_list]:
        reference = repo.references[function.module].get(decorator)
        builtin = isinstance(reference, renamecheck.Unresolved) and reference.kind == "builtin"
        if not (builtin and ast.unparse(decorator) in TYPED_DECORATORS):
            found.append((f"the decorator {ast.unparse(decorator)}", repo.site(function.module, decorator)))
    cls = rename_members._owner_class(function) if function.scope else None
    if cls is not None and repo.hierarchy.is_class(cls):
        found += _method_values(repo, cls, function)
        if function.name in ("__init__", "__new__"):
            found += class_escapes(repo, cls) + _computed_class_calls(repo, cls, spelling)
    return sorted(set(found), key=lambda f: (f[1].path, f[1].line, f[0]))


def _method_values(
    repo: rename_members._Repo, cls: renamecheck.Binding, function: renamecheck.Binding
) -> list[tuple[str, rename_members._Site]]:
    """Every .<method> read and not called that may be the method's: unresolved, or a class's in its family (DA-12
    judges the method's own)."""
    family = {*repo.hierarchy.mro(cls), *repo.subclasses(cls)}
    found: list[tuple[str, rename_members._Site]] = []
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
            kin = isinstance(reference, renamecheck.Binding) and bool(reference.scope)
            if rename_members._is_open(reference) or (kin and rename_members._owner_class(reference) in family):
                found.append((f"the bound method {ast.unparse(node)} used as a value", repo.site(module, node)))
    return found


def class_escapes(repo: rename_members._Repo, cls: renamecheck.Binding) -> list[tuple[str, rename_members._Site]]:
    """Every use of the class or a subclass of it as a value, and each decorator on one that is not a dataclass's."""
    family = {cls, *repo.subclasses(cls)}
    found: list[tuple[str, rename_members._Site]] = []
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
    return found


def _computed_class_calls(
    repo: rename_members._Repo, cls: renamecheck.Binding, spelling: str
) -> list[tuple[str, rename_members._Site]]:
    """Every call passing the keyword, or **, to type(x), x.__class__ or the first parameter of a method of the class,
    its bases or its subclasses: a class no keyword rewrite sees."""
    family = {*repo.hierarchy.mro(cls), *repo.subclasses(cls)}
    found: list[tuple[str, rename_members._Site]] = []
    for module in sorted(repo.index):
        references = repo.references[module]
        for call in repo.calls[module]:
            if not any(k.arg in (spelling, None) for k in call.keywords):
                continue
            callee = call.func
            computed = (isinstance(callee, ast.Attribute) and callee.attr == "__class__") or (
                isinstance(callee, ast.Call)
                and len(callee.args) == 1
                and outside_object(repo, module, callee.func) is type
            )
            own = isinstance(callee, ast.Name) and repo.hierarchy.receiver_class(references.get(callee)) in family
            if computed or own:
                found.append((f"the class {ast.unparse(callee)} used as a value", repo.site(module, call)))
    return found


def _function_nodes(
    repo: rename_members._Repo, function: renamecheck.Binding
) -> list[ast.FunctionDef | ast.AsyncFunctionDef]:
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
