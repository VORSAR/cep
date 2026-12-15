"""The Python proof's removals and body changes (the design note's §3.5 and §3.6), and the reach the test ledger
shares: which helpers only the listed tests reach."""

import ast
import builtins
import collections
import copy
import dataclasses
import unittest
from collections.abc import Callable, Collection, Mapping

from gate.bench import rename_byname, rename_map, rename_scopes

DEFINITIONS = (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)


def definitions(body: list[ast.stmt]) -> dict[str, ast.stmt]:
    """Each name a body's def, class or assignment binds, mapped to its statement (an import binds no helper)."""
    found: dict[str, ast.stmt] = {}
    for statement in body:
        if isinstance(statement, DEFINITIONS):
            found[statement.name] = statement
        elif isinstance(statement, (ast.Assign, ast.AnnAssign)):
            targets = statement.targets if isinstance(statement, ast.Assign) else [statement.target]
            for target in targets:
                for node in ast.walk(target):
                    if isinstance(node, ast.Name):
                        found[node.id] = statement
    return found


def object_node(index: Mapping[str, rename_scopes.PyModule], key: str) -> ast.stmt | None:
    """The statement of an object key <module>:<name>[.<member>…]: a module-level def, class or assignment, or a
    member of a class; None when the key names none."""
    module, _, qualname = key.partition(":")
    if module not in index or not qualname:
        return None
    body: list[ast.stmt] = index[module].tree.body
    node: ast.stmt | None = None
    for part in qualname.split("."):
        node = definitions(body).get(part)
        if node is None:
            return None
        body = node.body if isinstance(node, ast.ClassDef) else []
    return node


def root_key(index: Mapping[str, rename_scopes.PyModule], root: str) -> str:
    """A root as an object key: <module>:<qualname> as given, or a test id py:<module>.<Class>.<method> split at the
    longest module prefix the index holds."""
    if not root.startswith("py:"):
        return root
    parts = root.removeprefix("py:").split(".")
    for k in range(len(parts) - 1, 0, -1):
        if ".".join(parts[:k]) in index:
            return f"{'.'.join(parts[:k])}:{'.'.join(parts[k:])}"
    return root


def reached_helpers(modules: Mapping[str, str], roots: Collection[str]) -> frozenset[str]:
    """Every module-level object and class member the roots reach, the roots left out, as <module>:<qualname> keys:
    modules maps a repository path to its text, roots are object keys or py: test ids. A reference reaches the object it
    resolves to (through imports, to the module that defines it); a use of a class reaches every member of it, so a
    fake's method is reached by every test that builds the fake; each reached object's own references are followed."""
    index = rename_scopes.index_modules(dict(modules))
    start = {root_key(index, root) for root in roots}
    return frozenset(_Reach(index).from_keys(start) - start)


class _Reach:
    """The reference graph of one side: which objects a key or a statement reaches."""

    def __init__(self, index: Mapping[str, rename_scopes.PyModule]) -> None:
        self.index = dict(index)
        self.hierarchy = rename_scopes.Hierarchy(self.index)
        self.found: dict[str, dict[ast.expr, rename_scopes.Reference]] = {}

    def references(self, module: str) -> dict[ast.expr, rename_scopes.Reference]:
        if module not in self.found:
            self.found[module] = rename_scopes.references(self.index, module, self.hierarchy)
        return self.found[module]

    def direct(self, module: str, nodes: list[ast.AST]) -> list[tuple[str, int]]:
        """The objects the references inside nodes resolve to, each with the line of its reference, in source order."""
        found = self.references(module)
        targets: list[tuple[str, int]] = []
        for node in nodes:
            for inner in ast.walk(node):
                reference = found.get(inner) if isinstance(inner, ast.expr) else None
                if isinstance(reference, rename_scopes.Binding) and reference.holder < 0:
                    target = f"{reference.module}:{'.'.join((*reference.scope, reference.name))}"
                    if object_node(self.index, target) is not None:
                        targets.append((target, inner.lineno))
        return sorted(targets, key=lambda t: t[1])

    def from_keys(self, keys: Collection[str], nodes: Collection[tuple[str, ast.AST]] = ()) -> set[str]:
        """Every object reached from the keys' statements and from the (module, node) statements, a reached class with
        every member; a key is in the result only when something reaches it."""
        reached: set[str] = set()
        pending: list[tuple[str, list[ast.AST], bool]] = []
        for key in sorted(keys):
            node = object_node(self.index, key)
            if node is not None:
                pending.append((key, [node], False))
        pending += [(f"{module}:", [node], False) for module, node in nodes]
        walked: set[str] = set()
        while pending:
            key, statements, is_reached_class = pending.pop()
            targets = {target for target, _ in self.direct(key.partition(":")[0], statements)}
            node = statements[0]
            if is_reached_class and isinstance(node, ast.ClassDef):
                targets |= {f"{key}.{name}" for name in definitions(node.body)}
            for target in sorted(targets):
                reached.add(target)
                if target not in walked:
                    walked.add(target)
                    target_node = object_node(self.index, target)
                    assert target_node is not None
                    pending.append((target, [target_node], True))
        return reached


# The compares of a removal and a body change: each changed module's statements as elements — a module-level def,
# class header, class member, assignment, import or other statement — compared as in a rename, with each kind's
# exemptions.

HARNESS_FUNCTIONS = ("setUpModule", "tearDownModule", "load_tests")
CLASS_HARNESS = ("setUp", "tearDown", "setUpClass", "tearDownClass", "addClassCleanup")
INHERITED_REFUSAL = "an inherited run is removed only by the split that causes it"
Result = tuple[list[str], list[str], list[str], int, int, int]


def _is_harness_name(name: str) -> bool:
    """Whether a name, bound in a test module, changes how Python or unittest reads the module: load_tests, a setUp or
    tearDown name, or any dunder name. unittest looks setUpModule, tearDownModule and load_tests up with getattr and
    walks dir(module), so the module's own __getattr__ and __dir__ answer for them."""
    return name == "load_tests" or name.startswith(("setUp", "tearDown")) or (name[:2] == name[-2:] == "__")


def is_support_module(module: str) -> bool:
    return module.rpartition(".")[2].startswith("support")


@dataclasses.dataclass(frozen=True)
class _Element:
    key: str  # <module>:<qualname>, or <module>:#<label> for a statement that binds no object
    label: str  # how a difference names it: the qualname, "statement <k>" or "expression <k>"
    dump: str
    node: ast.AST
    kind: str  # "object", "class", "member", "test", "import", "expression", "statement"


def _strip_docstring(body: list[ast.stmt]) -> list[ast.stmt]:
    first = body[0] if body else None
    is_doc = (
        isinstance(first, ast.Expr) and isinstance(first.value, ast.Constant) and isinstance(first.value.value, str)
    )
    return body[1:] if is_doc else body


def _dump(node: ast.AST) -> str:
    """A statement's text with every docstring inside it removed."""
    copied = copy.deepcopy(node)
    for inner in ast.walk(copied):
        if isinstance(inner, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            inner.body = _strip_docstring(inner.body) or [ast.Pass()]
    return ast.dump(copied, include_attributes=False)


def _elements(module: rename_scopes.PyModule, name: str, blanked: Collection[str]) -> list[_Element]:
    """A module's elements in source order; a test whose key is in blanked has its body replaced by pass."""
    elements: list[_Element] = []
    expressions = 0
    for k, statement in enumerate(_strip_docstring(module.tree.body), 1):
        if isinstance(statement, ast.ClassDef):
            header = copy.copy(statement)
            header.body = []
            elements.append(_Element(f"{name}:{statement.name}", statement.name, _dump(header), statement, "class"))
            for member_name, member in definitions(_strip_docstring(statement.body)).items():
                key = f"{name}:{statement.name}.{member_name}"
                is_test = isinstance(member, (ast.FunctionDef, ast.AsyncFunctionDef)) and member_name.startswith("test")
                text = "pass" if key in blanked else _dump(member)
                kind = "test" if is_test else "member"
                elements.append(_Element(key, f"{statement.name}.{member_name}", text, member, kind))
            for j, member in enumerate(_strip_docstring(statement.body), 1):
                if isinstance(member, ast.Expr):
                    key = f"{name}:{statement.name}.#expression {j}"
                    label = f"{statement.name}.expression {j}"
                    elements.append(_Element(key, label, _dump(member), member, "member"))
        elif isinstance(statement, (ast.Import, ast.ImportFrom)):
            elements.append(_Element(f"{name}:#statement {k}", f"statement {k}", _dump(statement), statement, "import"))
        elif isinstance(statement, ast.Expr):
            expressions += 1
            label = f"expression {expressions}"
            elements.append(_Element(f"{name}:#{label}", label, _dump(statement), statement, "expression"))
        elif names := sorted(definitions([statement])):
            elements.append(_Element(f"{name}:{names[0]}", names[0], _dump(statement), statement, "object"))
        else:
            elements.append(
                _Element(f"{name}:#statement {k}", f"statement {k}", _dump(statement), statement, "statement")
            )
    return elements


def _test_id_key(index: Mapping[str, rename_scopes.PyModule], test_id: str) -> tuple[str, str] | None:
    """A py: test id as (module, Class.method) with the module a module of the side; None when no prefix is one."""
    key = root_key(index, test_id)
    module, _, qualname = key.partition(":")
    return (module, qualname) if module in index and qualname.count(".") == 1 else None


def _is_test(index: Mapping[str, rename_scopes.PyModule], test_id: str) -> bool:
    found = _test_id_key(index, test_id)
    if found is None:
        return False
    module, qualname = found
    node = object_node(index, f"{module}:{qualname}")
    return isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)) and node.name.startswith("test")


def _test_ids(index: Mapping[str, rename_scopes.PyModule], module: str) -> set[str]:
    """The py: ids of a test module's own test methods."""
    if module not in index or not rename_map.is_test_module(module):
        return set()
    return {
        f"py:{module}.{statement.name}.{name}"
        for statement in index[module].tree.body
        if isinstance(statement, ast.ClassDef)
        for name, member in definitions(statement.body).items()
        if isinstance(member, (ast.FunctionDef, ast.AsyncFunctionDef)) and name.startswith("test")
    }


def _defining_key(hierarchy: rename_scopes.Hierarchy, test_id: str) -> str:
    """The key of the method a py: test id runs: its class's own test method, or the one the class inherits from a
    repo class; "" when the id names no test of the side."""
    found = _test_id_key(hierarchy.index, test_id)
    if found is None:
        return ""
    module, qualname = found
    owner, _, method = qualname.partition(".")
    cls = rename_scopes.Binding(module, (), owner)
    if not method.startswith("test") or not hierarchy.is_class(cls):
        return ""
    for base in hierarchy.mro(cls):
        node = hierarchy.node(base)
        member = definitions(node.body).get(method) if node is not None else None
        if isinstance(member, (ast.FunctionDef, ast.AsyncFunctionDef)):
            return "" if base.scope else f"{base.module}:{base.name}.{method}"
    return ""


def _is_collected(hierarchy: rename_scopes.Hierarchy, cls: rename_scopes.Binding) -> bool:
    """Whether a class has a base outside the repo somewhere in its resolution order (unittest.TestCase, for a test
    class): a class with repo bases only, or none, is a mixin unittest never runs by itself."""
    for base in hierarchy.mro(cls):
        node = hierarchy.node(base)
        if node is not None and any(hierarchy.base_class(base.module, expr) is None for expr in node.bases):
            return True
    return False


def _runner_ids(hierarchy: rename_scopes.Hierarchy, key: str) -> set[str]:
    """Every py: id under which unittest runs the test method at key: its own class's, and each repo class's that
    inherits the method without overriding it."""
    method = key.rpartition(".")[2]
    found: set[str] = set()
    for module in sorted(hierarchy.index):
        for statement in hierarchy.index[module].tree.body:
            if not isinstance(statement, ast.ClassDef):
                continue
            test_id = f"py:{module}.{statement.name}.{method}"
            cls = rename_scopes.Binding(module, (), statement.name)
            if _defining_key(hierarchy, test_id) == key and _is_collected(hierarchy, cls):
                found.add(test_id)
    return found


def _key_id(key: str) -> str:
    return "py:" + key.replace(":", ".", 1)


def _harness_name(element: _Element, classes_with_kept_tests: set[str]) -> str:
    """The harness name of an element a removal or body change may not change, "" when it is none."""
    module, _, qualname = element.key.partition(":")
    if element.kind == "expression" or (element.kind == "object" and qualname in HARNESS_FUNCTIONS):
        return element.label
    owner, _, member = qualname.partition(".")
    is_class_harness = member in CLASS_HARNESS or member.startswith("#expression")
    if element.kind == "member" and is_class_harness and f"{module}:{owner}" in classes_with_kept_tests:
        return element.label
    return ""


class _Sides:
    """Both sides' modules, elements and reach for a removal or a body change."""

    def __init__(self, before: dict[str, str], after: dict[str, str], modules: list[str], blanked: Collection[str]):
        self.index = (rename_scopes.index_modules(before), rename_scopes.index_modules(after))
        self.modules = modules
        self.paths = {**{m: p.path for m, p in self.index[0].items()}, **{m: p.path for m, p in self.index[1].items()}}
        self.elements = tuple(
            {m: _elements(index[m], m, blanked) for m in modules if m in index} for index in self.index
        )
        self.reach = (_Reach(self.index[0]), _Reach(self.index[1]))
        self.written = rename_byname.Written(self.index[1])
        # every other module of a side: a test or a helper there may use a compared module's helper
        self.outside = tuple(
            {m: _elements(index[m], m, ()) for m in sorted(index) if m not in modules} for index in self.index
        )

    def keyed(self, side: int) -> dict[str, _Element]:
        return {e.key: e for m in sorted(self.elements[side]) for e in self.elements[side][m]}

    def everyone(self, side: int) -> dict[str, _Element]:
        """The compared modules' elements and every other module's at a side: the users a helper may have."""
        outside = {e.key: e for m in self.outside[side] for e in self.outside[side][m]}
        return {**outside, **self.keyed(side)}

    def others_reach(self, side: int, listed: set[str]) -> tuple[set[str], set[str]]:
        """(what the listed tests reach, what every other element reaches) at a side; the other elements are every
        element the listed tests neither are nor reach, and every statement that binds no object."""
        reach = self.reach[side]
        keyed = self.everyone(side)
        of_listed = reach.from_keys(listed & keyed.keys())
        others = {
            k
            for k, e in keyed.items()
            if k not in listed and k not in of_listed and ":#" not in k and e.kind != "class"
        }
        # a statement that binds no object, and a class header's bases, keywords and decorators (its members are
        # elements of their own)
        loose: list[tuple[str, ast.AST]] = [(k.partition(":")[0], e.node) for k, e in keyed.items() if ":#" in k]
        for k, e in keyed.items():
            if e.kind == "class" and k not in of_listed and isinstance(e.node, ast.ClassDef):
                header = [*e.node.bases, *e.node.keywords, *e.node.decorator_list]
                loose += [(k.partition(":")[0], node) for node in header]
        return of_listed, reach.from_keys(others, loose)

    def user(self, side: int, helper: str, listed: set[str], accepted: set[str]) -> tuple[str, int] | None:
        """The first element outside the listed tests and the accepted helpers that refers to the helper (or to its
        class, for a member), with the line of the reference."""
        owner = helper.rpartition(".")[0] if helper.count(".") > helper.partition(":")[0].count(".") else ""
        wanted = {helper, owner} - {""}
        for key, element in sorted(
            self.everyone(side).items(), key=lambda item: (item[0].partition(":")[0], item[1].node.lineno)
        ):
            if key in listed or key in accepted or key in wanted or (owner and key.startswith(owner + ".")):
                continue
            nodes = (
                element.node.bases + element.node.decorator_list
                if isinstance(element.node, ast.ClassDef)
                else [element.node]
            )
            for target, line in self.reach[side].direct(key.partition(":")[0], list(nodes)):
                if target in wanted:
                    return key, line
        return None


def _module_of(path: str) -> str:
    return rename_scopes.module_of_path(path) if path.endswith(".py") else ""


def _judge(
    sides: _Sides, listed: tuple[set[str], set[str]], exempt: tuple[set[str], set[str]], kind: str
) -> tuple[list[str], list[str], dict[str, int], set[str]]:
    """The compare both kinds share: (refused, differ, the accepted helpers each with the side they were judged at, the
    keys reported). listed are the listed tests' keys per side (blanked to pass), exempt the keys a side may lack."""
    keyed = (sides.keyed(0), sides.keyed(1))
    refused: list[str] = []
    differ: list[str] = []
    kept_classes = [
        {k.rpartition(".")[0] for k, e in keyed[side].items() if e.kind == "test" and k not in listed[side]}
        for side in (0, 1)
    ]
    reach = [sides.others_reach(side, listed[side]) for side in (0, 1)]
    accepted: dict[str, int] = {}
    reported: set[str] = set()
    for key in sorted(keyed[0].keys() | keyed[1].keys()):
        old, new = keyed[0].get(key), keyed[1].get(key)
        if (old is None and key in exempt[1]) or (new is None and key in exempt[0]):
            continue
        if old is not None and new is not None and old.dump == new.dump:
            continue
        element = new or old
        assert element is not None
        module = key.partition(":")[0]
        harness = _harness_name(old, kept_classes[0]) if old else ""
        harness = harness or (_harness_name(new, kept_classes[1]) if new else "")
        if harness:
            refused.append(f"{module}: {harness} is harness; a {kind} does not change it")
            continue
        if element.kind in ("import", "statement"):
            # keyed by position: in a module at both sides the order check judges them; a module on one side only may
            # hold any import and no other statement
            if element.kind == "statement" and (module not in sides.elements[0] or module not in sides.elements[1]):
                differ.append(f"{module}: {element.label} differs")
                reported.add(key)
            continue
        if element.kind == "test":
            reported.add(key)
            if kind == "body change" and key not in listed[0] | listed[1]:
                differ.append(f"{module}: {element.label} differs and changed does not list it")
            elif old is not None and new is not None:
                differ.append(f"{module}: {element.label} differs")
            continue
        judged = [side for side, at in ((0, old), (1, new)) if at is not None]
        is_reached = kind == "body change" or (key in reach[0][0] and new is None)
        if is_reached and all(key not in reach[side][1] for side in judged):
            accepted[key] = judged[0]
            continue
        reported.add(key)
        found = next((u for side in judged if (u := sides.user(side, key, listed[side], set(accepted)))), None)
        if kind == "body change" and found is not None:
            user, line = found
            path = sides.paths[user.partition(":")[0]]
            differ.append(
                f"{key.replace(':', '.', 1)} differs and is used by {user.replace(':', '.', 1)} ({path}:{line}); "
                "list every test it changes"
            )
        else:
            differ.append(f"{module}: {element.label} differs")
    return refused, differ, accepted, reported


def _import_names(statement: ast.Import | ast.ImportFrom) -> list[str]:
    """The names an import statement binds, in its order."""
    return [(alias.asname or alias.name).partition(".")[0] for alias in statement.names]


def _without_unused_imports(
    elements: list[_Element], after: ast.Module, module: str, unseen: Callable[[str], bool]
) -> tuple[list[tuple[str, str]], list[str]]:
    """A before side's elements as (label, text) with every imported name that the module neither imports nor uses at
    the after side, and that no other code may read by its spelling then (unseen), taken out of its import (the whole
    statement when it binds no other name), and the printed line of each name taken out."""
    imported_after = {
        name for s in after.body if isinstance(s, (ast.Import, ast.ImportFrom)) for name in _import_names(s)
    }
    used_after = {node.id for node in ast.walk(after) if isinstance(node, ast.Name)}
    kept: list[tuple[str, str]] = []
    printed: list[str] = []
    for element in elements:
        node = element.node
        if element.kind != "import" or not isinstance(node, (ast.Import, ast.ImportFrom)):
            kept.append((element.label, element.dump))
            continue
        names = _import_names(node)
        dropped = [n for n in names if n not in imported_after and n not in used_after and not unseen(n)]
        if not dropped:
            kept.append((element.label, element.dump))
            continue
        printed += [f"{module}: import {name} dropped; nothing uses it after" for name in dropped]
        reduced = copy.deepcopy(node)
        reduced.names = [alias for alias, name in zip(node.names, names, strict=True) if name not in dropped]
        if reduced.names:
            kept.append((element.label, _dump(reduced)))
    return kept, printed


BUILTIN_NAMES = frozenset(dir(builtins))


def _module_bindings(tree: ast.Module) -> list[str]:
    """Each binding of a name in a module's own scope, once per binding: what a statement outside every function and
    class body binds (a def's or class's name, an assignment's, an import's, a loop's, a with's, an except's, a
    pattern's), and each name a global statement anywhere declares. A comprehension's names count too, which only
    makes the rules reading this stricter."""
    names = [name for node in ast.walk(tree) if isinstance(node, ast.Global) for name in node.names]
    stack: list[ast.AST] = [tree]
    while stack:
        node = stack.pop()
        for child in ast.iter_child_nodes(node):
            match child:
                case ast.FunctionDef() | ast.AsyncFunctionDef() | ast.ClassDef():
                    names.append(child.name)
                    # its decorators, defaults, annotations and bases run in the module's scope; its body does not
                    stack += [part for part in ast.iter_child_nodes(child) if not any(part is s for s in child.body)]
                case ast.Lambda():
                    stack.append(child.args)
                case ast.Name(ctx=ast.Store() | ast.Del()):
                    names.append(child.id)
                case ast.alias():
                    names.append((child.asname or child.name).partition(".")[0])
                case ast.ExceptHandler(name=str()) | ast.MatchAs(name=str()) | ast.MatchStar(name=str()):
                    names.append(child.name)
                    stack.append(child)
                case ast.MatchMapping(rest=str()):
                    names.append(child.rest)
                    stack.append(child)
                case _:
                    stack.append(child)
    return names


def _occurs(node: ast.AST, name: str) -> bool:
    """Whether a node names name as a variable: reads, binds, declares or takes it as a parameter (an import's alias
    and a call's keyword are not variables)."""
    if isinstance(node, (ast.alias, ast.keyword)):
        return False
    if isinstance(node, (ast.Global, ast.Nonlocal)):
        return name in node.names
    return any(getattr(node, field, None) == name for field in ("id", "arg", "name", "rest"))


def _changed_regions(sides: _Sides, module: str, changed: Collection[str]) -> set[int]:
    """The nodes (by id) of a module's after side that lie in a changed body: a listed test or a function the proof
    accepts as changed with them, or the header of an accepted class. A module-level or class-level statement is never
    one: it runs as the module loads, for every test."""
    regions: set[int] = set()
    for element in sides.elements[1][module]:
        if element.key not in changed:
            continue
        node = element.node
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            parts: list[ast.AST] = [node]
        elif isinstance(node, ast.ClassDef) and element.kind == "class":
            parts = [*node.bases, *node.keywords, *node.decorator_list]
        else:
            continue
        regions.update(id(inner) for part in parts for inner in ast.walk(part))
    return regions


# The calls that make a plain value whatever their arguments are, never a class: a builtin's, and a function's of a
# standard module, spelled through that module's own import. Any other call may hand on a class.
PLAIN_BUILTINS = frozenset(
    {"bool", "bytes", "complex", "dict", "float", "frozenset", "int", "len", "list", "range", "set", "sorted", "str"}
    | {"tuple"}
)
PLAIN_FUNCTIONS = frozenset(
    {"re.compile"}
    | {f"os.path.{name}" for name in ("abspath", "basename", "dirname", "join", "normpath", "realpath", "relpath")}
)


def _bound_value(target: ast.expr, value: ast.expr, name: str) -> ast.expr | None:
    """The expression an assignment's target gives name: the value itself, or, when both sides are displays of one
    length with no starred item, the item at the name's place; None when the target does not bind name so."""
    match target, value:
        case ast.Name(id=found), _ if found == name:
            return value
        case ((ast.Tuple(elts=targets) | ast.List(elts=targets)), (ast.Tuple(elts=values) | ast.List(elts=values))):
            if len(targets) == len(values) and not any(isinstance(e, ast.Starred) for e in (*targets, *values)):
                pairs = zip(targets, values, strict=True)
                return next((v for t, item in pairs if (v := _bound_value(t, item, name)) is not None), None)
    return None


def _is_function_or_constant(tree: ast.Module, name: str) -> bool:
    """Whether a module binds name once, at its top level, to a function or a constant, never to what may be a class.
    A function is an undecorated def. A constant is a literal, an f-string, a container display or comprehension, a
    call of PLAIN_BUILTINS or PLAIN_FUNCTIONS, or an operator or comparison on constants, each operand such an
    expression or a name the module binds once to one. Everything else may be a class: another call's or a
    decorator's result, a name, an attribute, a subscript, a conditional, a boolean operator, an operator on a value of
    an unknown type. So is every name of a module that imports *, which may bind any of them again."""
    bound = collections.Counter(_module_bindings(tree))
    judged: dict[str, bool] = {}  # a name being judged is no constant: one read in its own value

    def is_plain_call(func: ast.expr) -> bool:
        if isinstance(func, ast.Name):
            return func.id in PLAIN_BUILTINS and func.id not in bound
        spelled = ast.unparse(func)
        root = spelled.partition(".")[0]
        return (
            spelled in PLAIN_FUNCTIONS
            and bound[root] == 1
            and any(
                alias.asname is None and alias.name.partition(".")[0] == root
                for statement in tree.body
                if isinstance(statement, ast.Import)
                for alias in statement.names
            )
        )

    def is_constant(value: ast.expr) -> bool:
        match value:
            case ast.Constant() | ast.JoinedStr() | ast.Tuple() | ast.List() | ast.Set() | ast.Dict():
                return True
            case ast.ListComp() | ast.SetComp() | ast.DictComp() | ast.GeneratorExp():
                return True
            case ast.Call(func=func):
                return is_plain_call(func)
            case ast.BinOp(left=left, right=right):
                return is_operand(left) and is_operand(right)
            case ast.UnaryOp(operand=operand):
                return is_operand(operand)
            case ast.Compare(left=left, comparators=others):
                return all(is_operand(part) for part in (left, *others))
        return False

    def is_operand(value: ast.expr) -> bool:
        if not isinstance(value, ast.Name):
            return is_constant(value)
        if value.id not in judged:
            judged[value.id] = False
            judged[value.id] = names_constant(value.id)
        return judged[value.id]

    def names_constant(name: str) -> bool:
        values = [
            value
            for statement in tree.body
            if isinstance(statement, (ast.Assign, ast.AnnAssign)) and statement.value is not None
            for target in (statement.targets if isinstance(statement, ast.Assign) else [statement.target])
            if (value := _bound_value(target, statement.value, name)) is not None
        ]
        return bound[name] == 1 and len(values) == 1 and is_constant(values[0])

    if "*" in bound or bound[name] != 1:
        return False
    judged[name] = False
    return names_constant(name) or any(
        isinstance(statement, (ast.FunctionDef, ast.AsyncFunctionDef))
        and statement.name == name
        and not statement.decorator_list
        for statement in tree.body
    )


def _is_outside_and_no_test_class(index: Mapping[str, rename_scopes.PyModule], source: str, name: str) -> bool:
    """Whether a from-import of name from source, a module outside the repository, brings no TestCase class: the object
    it binds is looked up in the pinned interpreter's standard library, the module's attribute before its submodule, as
    the import does. A name of any other module, or one the lookup does not find, may be a class. __future__ is refused:
    its import changes how the whole module compiles."""
    if source == "__future__" or rename_scopes.is_repo_module(index, source.partition(".")[0]):
        return False
    for module, attribute in ((source, name), (f"{source}.{name}", "")):
        if not rename_scopes.importable_stdlib(module):
            return False
        try:
            found: object = rename_scopes.import_isolated(module)
            found = getattr(found, attribute) if attribute else found
        except ImportError, AttributeError, Warning:
            continue
        return not (isinstance(found, type) and issubclass(found, unittest.TestCase))
    return False


def _brings_no_class(
    index: Mapping[str, rename_scopes.PyModule], importer: str, node: ast.Import | ast.ImportFrom, alias: ast.alias
) -> bool:
    """Whether an import's alias brings a module, a function or constant of a repository module
    (_is_function_or_constant), or a standard library name that is no test class (_is_outside_and_no_test_class).
    unittest's loader runs every TestCase class a test module holds, so an imported repository class, or a name the
    proof cannot resolve to one of these (a re-export), is never such a name. A submodule is one only when its package
    leaves the name alone: an import reads the package's own attribute, or asks its __getattr__, before it takes the
    submodule."""
    if isinstance(node, ast.Import) and not alias.asname:
        return True  # the name of a top-level package, always a module
    if isinstance(node, ast.Import):
        source, _, name = alias.name.rpartition(".")
    else:
        source, name = rename_byname.from_source(index[importer], node), alias.name
    if isinstance(node, ast.Import) or f"{source}.{name}" in index:
        return source not in index or not {name, "__getattr__", "*"} & set(_module_bindings(index[source].tree))
    if source in index:
        return _is_function_or_constant(index[source].tree, name)
    return _is_outside_and_no_test_class(index, source, name)


def _added_imports(
    sides: _Sides, module: str, changed: Collection[str]
) -> tuple[dict[str, tuple[str, ...]], list[str]]:
    """The names a body change adds to a module's imports, by the after side's import element: each a name the module
    did not bind before, no builtin and no harness or dunder name (_is_harness_name), bound at the after side by that
    import alone, bringing no class (_brings_no_class), and only read, every read inside a changed body
    (_changed_regions); and the printed line of each."""
    before_bound = set(_module_bindings(sides.index[0][module].tree))
    tree = sides.index[1][module].tree
    after_bound = _module_bindings(tree)
    regions = _changed_regions(sides, module, changed)

    def only_changed_bodies_read(name: str, statement: ast.Import | ast.ImportFrom) -> bool:
        """Whether name is read, and only read, only in changed bodies: a body that binds it again (an assignment, a
        parameter, a def or class, an import, a comprehension or except target, a global) would read its own binding,
        leaving the module's import unread. A read through a string (globals()["os"], getattr(module, "os")) is no
        occurrence, so a test that looks the name up that way is not seen."""
        own = {id(alias) for alias in statement.names}
        found = [
            node
            for node in ast.walk(tree)
            if _occurs(node, name)
            or (
                isinstance(node, ast.alias)
                and id(node) not in own
                and (node.asname or node.name).partition(".")[0] == name
            )
        ]
        reads = [node for node in found if isinstance(node, ast.Name) and isinstance(node.ctx, ast.Load)]
        return bool(reads) and len(reads) == len(found) and all(id(node) in regions for node in reads)

    added: dict[str, tuple[str, ...]] = {}
    printed: list[str] = []
    for element in sides.elements[1][module]:
        node = element.node
        if element.kind != "import" or not isinstance(node, (ast.Import, ast.ImportFrom)):
            continue
        names = tuple(
            name
            for alias, name in zip(node.names, _import_names(node), strict=True)
            if name != "*"
            and not _is_harness_name(name)
            and name not in before_bound
            and name not in BUILTIN_NAMES
            and after_bound.count(name) == 1
            and _brings_no_class(sides.index[1], module, node, alias)
            and only_changed_bodies_read(name, node)
        )
        if names:
            added[element.key] = names
            printed += [f"{module}: import {name} added; only changed bodies read it" for name in names]
    return added, printed


def _without_added_imports(elements: list[_Element], added: Mapping[str, tuple[str, ...]]) -> list[tuple[str, str]]:
    """An after side's elements as (label, text) with each name of added taken out of its import (the whole statement
    when it binds no other name)."""
    kept: list[tuple[str, str]] = []
    for element in elements:
        node = element.node
        if element.key not in added or not isinstance(node, (ast.Import, ast.ImportFrom)):
            kept.append((element.label, element.dump))
            continue
        reduced = copy.deepcopy(node)
        names = _import_names(node)
        reduced.names = [alias for alias, name in zip(node.names, names, strict=True) if name not in added[element.key]]
        if reduced.names:
            kept.append((element.label, _dump(reduced)))
    return kept


def _order_differences(
    sides: _Sides,
    skip: set[str],
    first_difference: Callable[[list[tuple[str, str]], list[tuple[str, str]]], str],
    changed: Collection[str] = (),
) -> tuple[list[str], list[str]]:
    """Each module present at both sides whose elements, those judged above taken out, are not equal in order, an
    import name nothing uses after dropped from the before side and, with changed (a body change's listed tests and
    accepted helpers), an import name only changed bodies read taken out of the after side (both printed); (differ,
    printed)."""
    differ: list[str] = []
    printed: list[str] = []
    for module in sides.modules:
        if module not in sides.elements[0] or module not in sides.elements[1]:
            continue
        old, dropped = _without_unused_imports(
            [e for e in sides.elements[0][module] if e.key not in skip],
            sides.index[1][module].tree,
            module,
            rename_byname.read_unseen(sides.written, module),
        )
        added, gained = _added_imports(sides, module, changed) if changed else ({}, [])
        new = _without_added_imports([e for e in sides.elements[1][module] if e.key not in skip], added)
        if difference := first_difference(old, new):
            differ.append(f"{module}: {difference} differs")
        else:
            printed += dropped + gained
    return differ, printed


def compare_removed(
    before: dict[str, str],
    after: dict[str, str],
    rmap: rename_map.RenameMap,
    changed: frozenset[str],
    *,
    forms: object = None,
    first_difference: Callable[[list[tuple[str, str]], list[tuple[str, str]]], str],
) -> Result:
    """The removal group's verdict (the design note's §3.5): each listed test gone, the helpers only the removed tests
    reached free to go with it (each printed), the harness unchanged, every lost test id listed."""
    del forms  # a removal compares the modules' own text: no name moves or is renamed
    before_index, after_index = rename_scopes.index_modules(before), rename_scopes.index_modules(after)
    refused: list[str] = []
    for i, entry in enumerate(rmap.removed):
        if entry.what == "inherited-run":
            refused.append(f"removed[{i}]: {INHERITED_REFUSAL}")
        elif not _is_test(before_index, entry.id):
            refused.append(f"removed[{i}]: {entry.id} is not a test at the before side")
    if refused:
        return refused, [], [], 0, 0, 0
    keys = {entry.id: "{}:{}".format(*_test_id_key(before_index, entry.id) or ("", "")) for entry in rmap.removed}
    modules = sorted({_module_of(p) for p in changed} - {""} | {k.partition(":")[0] for k in keys.values()})
    sides = _Sides(before, after, modules, ())
    differ: list[str] = []
    still: set[str] = set()
    for i, entry in enumerate(rmap.removed):
        module, _, qualname = keys[entry.id].partition(":")
        owner, _, method = qualname.partition(".")
        cls = rename_scopes.Binding(module, (), owner)
        hierarchy = rename_scopes.Hierarchy(after_index)
        if module in after_index and hierarchy.is_class(cls) and hierarchy.lookup(cls, method) is not None:
            differ.append(f"removed[{i}]: {entry.id} is still a test after")
            still.add(keys[entry.id])
    listed = set(keys.values()) - still
    hierarchy_before = rename_scopes.Hierarchy(before_index)
    for entry in rmap.removed:
        for runner in sorted(_runner_ids(hierarchy_before, keys[entry.id]) - {e.id for e in rmap.removed}):
            differ.append(f"{runner} inherits {entry.id} and is removed with it")
    removed_classes = {
        k.rpartition(".")[0]
        for k in listed
        if k.rpartition(".")[0] not in sides.keyed(1)
        and all(
            t in listed
            for t, e in sides.keyed(0).items()
            if e.kind == "test" and t.startswith(k.rpartition(".")[0] + ".")
        )
    }
    exempt_before = listed | {
        k for k in sides.keyed(0) if k.partition(".")[0] in removed_classes or k in removed_classes
    }
    found, differences, accepted, reported = _judge(sides, (listed, set()), (exempt_before, set()), "removal")
    refused += found
    if refused:
        return refused, [], [], 0, 0, 0
    differ += differences
    listed_ids = {entry.id for entry in rmap.removed}
    for module in modules:
        for test_id in sorted(_test_ids(before_index, module) - _test_ids(after_index, module) - listed_ids):
            differ.append(f"{test_id} is removed and the map does not list it")
    order_differ, dropped = _order_differences(
        sides, exempt_before | set(accepted) | reported | still, first_difference
    )
    differ += order_differ
    printed = []
    for entry in rmap.removed:
        reached = sides.reach[0].from_keys({keys[entry.id]})
        for helper in sorted(h for h in accepted if h in reached):
            printed.append(f"removed with {entry.id}: {helper.replace(':', '.', 1)}")
    printed += dropped
    statements = sum(len(elements) for elements in sides.elements[1].values())
    return [], _unique(differ), _unique(printed), len(modules), statements, len(rmap.removed)


def compare_changed(
    before: dict[str, str],
    after: dict[str, str],
    rmap: rename_map.RenameMap,
    changed: frozenset[str],
    *,
    forms: object = None,
    first_difference: Callable[[list[tuple[str, str]], list[tuple[str, str]]], str],
) -> Result:
    """The body-change group's verdict (the design note's §3.6): the listed tests' bodies replaced by pass at both
    sides, the helpers only listed tests reach free to differ, the harness unchanged, test files only."""
    del forms  # a body change compares the modules' own text: no name moves or is renamed
    before_index, after_index = rename_scopes.index_modules(before), rename_scopes.index_modules(after)
    refused: list[str] = []
    hierarchies = (rename_scopes.Hierarchy(before_index), rename_scopes.Hierarchy(after_index))
    for i, entry in enumerate(rmap.changed):
        if not any(_defining_key(hierarchy, entry.id) for hierarchy in hierarchies):
            refused.append(f"changed[{i}]: {entry.id} is at neither side")
    for path in sorted(changed):
        module = _module_of(path)
        if module and not (rename_map.is_test_module(module) or is_support_module(module)):
            refused.append(f"changed: {path} is not a test file; a body change changes test files only")
    if refused:
        return refused, [], [], 0, 0, 0
    keys = [{key for entry in rmap.changed if (key := _defining_key(hierarchy, entry.id))} for hierarchy in hierarchies]
    listed_ids = {entry.id for entry in rmap.changed}
    unlisted_runs = _unique(
        [
            f"{runner} inherits {_key_id(key)} and changed does not list it"
            if runner != _key_id(key)
            else f"{runner} is the method a listed test inherits and changed does not list it"
            for side, hierarchy in enumerate(hierarchies)
            for key in sorted(keys[side])
            for runner in sorted(_runner_ids(hierarchy, key) - listed_ids)
        ]
    )
    modules = sorted({_module_of(p) for p in changed} - {""} | {k.partition(":")[0] for side in keys for k in side})
    sides = _Sides(before, after, modules, keys[0] | keys[1])
    listed = (keys[0], keys[1])
    found, differ, accepted, reported = _judge(sides, listed, listed, "body change")
    if found:
        return found, [], [], 0, 0, 0
    differ = unlisted_runs + differ
    order_differ, dropped = _order_differences(
        sides, (keys[0] ^ keys[1]) | set(accepted) | reported, first_difference, keys[1] | set(accepted)
    )
    differ += order_differ
    statements = sum(len(elements) for elements in sides.elements[1].values())
    return [], _unique(differ), dropped, len(modules), statements, len(rmap.changed)


def _unique(lines: list[str]) -> list[str]:
    seen: set[str] = set()
    return [line for line in lines if not (line in seen or seen.add(line))]
