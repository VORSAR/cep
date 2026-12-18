"""The Python proof's removals and body changes (the design note's §3.5 and §3.6), and the reach the test ledger
shares: which helpers only the listed tests reach."""

import ast
import builtins
import collections
import copy
import dataclasses
import re
import unittest
from collections.abc import Callable, Collection, Iterator, Mapping

from gate.bench import rename_brings, rename_given, rename_looks, rename_map, rename_reach, rename_scopes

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


def _bindings(scope: ast.Module | ast.ClassDef) -> dict[str, list[ast.stmt]]:
    """Each name the defs, classes and assignments of a module or a class bind, mapped to every statement that binds it,
    in order. A class's import binds a member of it; a module's only passes on an object of another module."""
    found: dict[str, list[ast.stmt]] = {}
    for statement in scope.body:
        for name in _members([statement]) if isinstance(scope, ast.ClassDef) else definitions([statement]):
            found.setdefault(name, []).append(statement)
    return found


def _members(body: list[ast.stmt]) -> list[str]:
    """Each name statements of a class body bind, an import's too."""
    imports = [s for s in body if isinstance(s, (ast.Import, ast.ImportFrom))]
    return sorted({*definitions(body), *(name for s in imports for name in _import_names(s))})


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
        self._bound: dict[int, dict[str, list[ast.stmt]]] = {}  # a module's or class's node, by id -> _bindings
        self._nodes: dict[str, list[ast.stmt]] = {}
        self._direct: dict[int, list[tuple[str, int]]] = {}  # a node, by id -> direct
        self._handed: dict[int, list[tuple[str, int]]] = {}  # a node, by id -> handed

    def nodes(self, key: str) -> list[ast.stmt]:
        """Every statement that binds an object key, in source order: a property's getter and its setter bind one."""
        if key not in self._nodes:
            module, _, qualname = key.partition(":")
            scopes: list[ast.Module | ast.stmt] = [self.index[module].tree] if module in self.index else []
            for part in qualname.split("."):
                bodies = [s for s in scopes if isinstance(s, (ast.Module, ast.ClassDef))]
                for scope in bodies:
                    if id(scope) not in self._bound:
                        self._bound[id(scope)] = _bindings(scope)
                scopes = [s for scope in bodies for s in self._bound[id(scope)].get(part, [])]
            self._nodes[key] = scopes
        return self._nodes[key]

    def references(self, module: str) -> dict[ast.expr, rename_scopes.Reference]:
        if module not in self.found:
            self.found[module] = rename_scopes.references(self.index, module, self.hierarchy)
        return self.found[module]

    def direct(self, module: str, node: ast.AST) -> list[tuple[str, int]]:
        """The objects the references inside a node resolve to, each with the line of its reference, in source order."""
        if id(node) not in self._direct:
            self._direct[id(node)] = [(target, inner.lineno) for inner, target in self._targets(module, node)]
        return self._direct[id(node)]

    def handed(self, module: str, node: ast.AST) -> list[tuple[str, int]]:
        """The same, without a class that a node only reads a member of: `Case.want` gives nobody the class, while
        `Case` alone, or an attribute the repository does not define on it (`Case.mro`), may. A `del` of the name only
        unbinds it."""
        if id(node) not in self._handed:
            targets = [
                (n, t) for n, t in self._targets(module, node) if not isinstance(getattr(n, "ctx", None), ast.Del)
            ]
            resolved = {id(inner) for inner, _ in targets}
            attributes = [n for n in ast.walk(node) if isinstance(n, ast.Attribute)]
            read_on = {id(attribute.value) for attribute in attributes if id(attribute) in resolved}
            self._handed[id(node)] = [(target, n.lineno) for n, target in targets if id(n) not in read_on]
        return self._handed[id(node)]

    def _targets(self, module: str, node: ast.AST) -> list[tuple[ast.AST, str]]:
        """Each reference inside a node to an object of the index, with the object's key, in source order."""
        found = self.references(module)
        targets: list[tuple[ast.AST, str]] = []
        for inner in ast.walk(node):
            if isinstance(inner, (ast.Name, ast.Attribute, ast.Import, ast.ImportFrom)):
                for reference in self.hierarchy.denoted(module, inner, found.get(inner)):
                    if isinstance(reference, rename_scopes.Binding) and reference.holder < 0:
                        target = f"{reference.module}:{'.'.join((*reference.scope, reference.name))}"
                        if self.nodes(target):
                            targets.append((inner, target))
        return sorted(targets, key=lambda t: t[0].lineno)

    def from_keys(self, keys: Collection[str], nodes: Collection[tuple[str, ast.AST]] = ()) -> set[str]:
        """Every object reached from the keys' statements and from the (module, node) statements, a reached class with
        every member; a key is in the result only when something reaches it."""
        reached: set[str] = set()
        pending: list[tuple[str, list[ast.AST], bool]] = [
            (key, list(self.nodes(key)), False) for key in sorted(keys) if self.nodes(key)
        ]
        pending += [(f"{module}:", [node], False) for module, node in nodes]
        walked: set[str] = set()
        while pending:
            key, statements, is_reached = pending.pop()
            targets = {target for s in statements for target, _ in self.direct(key.partition(":")[0], s)}
            if is_reached:
                targets |= {f"{key}.{n}" for s in statements if isinstance(s, ast.ClassDef) for n in _members(s.body)}
            for target in sorted(targets):
                reached.add(target)
                if target not in walked:
                    walked.add(target)
                    pending.append((target, list(self.nodes(target)), True))
        return reached


# The compares of a removal and a body change: each changed module's statements as elements — a module-level def,
# class header, class-level statement, assignment, import or other statement — compared as in a rename, with each kind's
# exemptions.

SET_UP = ("setUp", "tearDown", "setUpClass", "tearDownClass")  # what unittest runs around every test of a class
# Every name unittest has on a test class: it calls or reads most of them for each test, and no test's text shows it.
UNITTEST_NAMES = frozenset(
    name
    for cls in (unittest.TestCase, unittest.IsolatedAsyncioTestCase, unittest.FunctionTestCase)
    for name in dir(cls)
)
INHERITED_REFUSAL = "an inherited run is removed only by the split that causes it"
# What unittest runs around a class's tests by the name alone, and the standard classes on which each is empty.
SET_UP_NAMES = frozenset({*SET_UP, "asyncSetUp", "asyncTearDown"})
EMPTY_SET_UPS = (unittest.TestCase, unittest.IsolatedAsyncioTestCase)
VALUE_MAKERS = frozenset({"bool", "bytes", "dict", "float", "frozenset", "int", "list", "set", "str", "tuple"})
Result = tuple[list[str], list[str], list[str], int, int, int]


def is_support_module(module: str) -> bool:
    return module.rpartition(".")[2].startswith("support")


@dataclasses.dataclass(frozen=True)
class _Element:
    key: str  # <module>:<qualname>, or <module>:[<class>.]#<label> for a statement that binds no object
    label: str  # how a difference names it: the qualname, "statement <k>" or "expression <k>"
    dump: str
    node: ast.AST
    kind: str  # "object", "class", "member", "test", "class statement", "import", "expression", "statement"
    names: tuple[str, ...] = ()  # the key of each object it binds: one statement may bind several
    owner: str = ""  # the key of the class whose body holds it

    @property
    def module(self) -> str:
        return self.key.partition(":")[0]

    def parts(self) -> list[ast.AST]:
        """What it runs or holds itself: of a class, what runs as it is made, since its body's statements are elements
        of their own."""
        return _header(self.node) if isinstance(self.node, ast.ClassDef) and self.kind == "class" else [self.node]

    def running(self) -> list[ast.AST]:
        """Its parts that may run what they name, or hand it on: not the plain bases of a class, since an heir takes
        what its base has under ids the map lists, and not a class's own `del`, import or type alias."""
        if self.kind == "class statement":
            return []
        bases = self.node.bases if isinstance(self.node, ast.ClassDef) and self.kind == "class" else []
        plain = [base for base in bases if isinstance(base, (ast.Name, ast.Attribute))]
        return [part for part in self.parts() if not any(part is base for base in plain)]


def _bound_beside(element: _Element) -> list[str]:
    """The names an element's statement binds in its scope beside its own: a walrus in a default, a decorator, a value
    or a base does, and what it gives another name shows in no reader of the element's."""
    own = {re.split("[:.]", key)[-1] for key in element.names}
    found: set[str] = set()
    stack: list[ast.AST] = [element.node] if own else []
    while stack:
        node = stack.pop()
        if isinstance(node, (*DEFINITIONS, ast.Lambda)):
            # its body is a scope of its own; what stands around the body is not
            body = node.body if isinstance(node.body, list) else [node.body]
            stack += [part for part in ast.iter_child_nodes(node) if not any(part is s for s in body)]
            continue
        if isinstance(node, ast.NamedExpr):
            found.add(node.target.id)
        stack += ast.iter_child_nodes(node)
    return sorted(found - own)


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
            key = f"{name}:{statement.name}"
            elements.append(_Element(key, statement.name, _dump(header), statement, "class", (key,)))
            elements += _class_elements(statement, key, blanked)
        elif isinstance(statement, (ast.Import, ast.ImportFrom)):
            elements.append(_Element(f"{name}:#statement {k}", f"statement {k}", _dump(statement), statement, "import"))
        elif isinstance(statement, ast.Expr):
            expressions += 1
            label = f"expression {expressions}"
            elements.append(_Element(f"{name}:#{label}", label, _dump(statement), statement, "expression"))
        elif names := sorted(definitions([statement])):
            keys = tuple(f"{name}:{bound}" for bound in names)
            elements.append(_Element(keys[0], names[0], _dump(statement), statement, "object", keys))
        else:
            elements.append(
                _Element(f"{name}:#statement {k}", f"statement {k}", _dump(statement), statement, "statement")
            )
    return elements


def _class_elements(cls: ast.ClassDef, owner: str, blanked: Collection[str]) -> Iterator[_Element]:
    """One element for each statement of a class's body, in order: two that bind one name are two elements under one
    key, and one that is no def, class or assignment (a del, an import, a type alias, an expression) keeps its place,
    an import with the members it binds. A pass does nothing, and is none."""
    for k, statement in enumerate(_strip_docstring(cls.body), 1):
        if isinstance(statement, ast.Pass):
            continue
        names = sorted(definitions([statement]))
        if not names:
            label = f"statement {k}"
            key = f"{owner}.#{label}"
            keys = tuple(f"{owner}.{bound}" for bound in _members([statement]))
            place = f"{cls.name}.{label}"
            yield _Element(key, place, _dump(statement), statement, "class statement", keys, owner)
            continue
        keys = tuple(f"{owner}.{bound}" for bound in names)
        is_test = isinstance(statement, (ast.FunctionDef, ast.AsyncFunctionDef)) and names[0].startswith("test")
        kind = "test" if is_test else "member"
        element = _Element(keys[0], f"{cls.name}.{names[0]}", _dump(statement), statement, kind, keys, owner)
        is_blank = is_test and keys[0] in blanked and not _bound_beside(element)
        yield dataclasses.replace(element, dump="pass") if is_blank else element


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


def _is_unittest_name(name: str) -> bool:
    """Whether unittest, or Python itself, uses a member of a test class by its name."""
    return name in UNITTEST_NAMES or (name.startswith("__") and name.endswith("__"))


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
        self.brings = tuple(rename_brings.Brings(index) for index in self.index)
        self.looks = tuple(
            rename_looks.Looks(
                reach.hierarchy, reach.references, reach.nodes, brings, lambda side=side: self.runs(side)
            )
            for side, (reach, brings) in enumerate(zip(self.reach, self.brings, strict=True))
        )
        # the compared modules' elements and every other module's at a side: a test or a helper of any of them may use a
        # compared module's helper
        self.everyone = tuple(
            [e for m in sorted(index) for e in (self.elements[side].get(m) or _elements(index[m], m, ()))]
            for side, index in enumerate(self.index)
        )
        self._runs: dict[int, dict[str, dict[str, str]]] = {}
        self._heirs: dict[int, dict[str, set[str]]] = {}

    def keyed(self, side: int) -> dict[str, list[_Element]]:
        """Each key's statements at a side, in source order: more than one where a name is bound more than once."""
        found: dict[str, list[_Element]] = {}
        for module in sorted(self.elements[side]):
            for element in self.elements[side][module]:
                found.setdefault(element.key, []).append(element)
        return found

    def is_rebound(self, side: int, element: _Element) -> bool:
        """Whether a name the element binds is bound again in its scope at a side, by a statement of any kind: which
        binding a reader gets then depends on when it reads, and the proof reads one."""
        module = self.index[side].get(element.module)
        if module is None:
            return False
        bodies = [s.body for s in self.reach[side].nodes(element.owner) if isinstance(s, ast.ClassDef)]
        bound = collections.Counter(
            name
            for body in (bodies if element.owner else [module.tree.body])
            for name in rename_brings.module_bindings(ast.Module(body, []))
        )
        return any(bound[key.rpartition("." if element.owner else ":")[2]] > 1 for key in element.names)

    def is_test_class(self, side: int, cls: rename_scopes.Binding) -> bool:
        """Whether unittest may run a class: a class of its resolution order has a base that is no repository class and
        that the proof does not know to be another standard class."""
        return any(found is None or issubclass(found, unittest.TestCase) for _, found in self.outside_bases(side, cls))

    def outside_bases(self, side: int, cls: rename_scopes.Binding) -> Iterator[tuple[ast.expr, type | None]]:
        """Each base that is no repository class of a class's resolution order, with the standard class it names, or
        None where the proof does not know it."""
        hierarchy = self.reach[side].hierarchy
        for owner in hierarchy.mro(cls):
            node = hierarchy.node(owner)
            for base in node.bases if node is not None else []:
                base = base.value if isinstance(base, ast.Subscript) else base
                if hierarchy.base_class(owner.module, base) is None:
                    found = self.brings[side].named_outside(owner.module, base)
                    yield base, found[0] if found is not None and isinstance(found[0], type) else None

    def calling_base(self, side: int, cls: str) -> str:
        """The first base of a test class, as it is written, that is no repository class and whose methods may call a
        member of the test; "" for none. unittest's are known by name (UNITTEST_NAMES), and a class that has only
        special methods calls nothing by itself."""
        module, _, name = cls.partition(":")
        for base, found in self.outside_bases(side, rename_scopes.Binding(module, (), name)):
            names = [n for n in dir(found) if not n.startswith("__")]
            calls = found is None or any(callable(getattr(found, n, None)) for n in names)
            if calls and not (found is not None and issubclass(found, unittest.TestCase)):
                return ast.unparse(base)
        return ""

    def heirs(self, side: int) -> dict[str, set[str]]:
        """Each class at a side -> the classes whose instances are its own too: itself and all that derive from it."""
        if side not in self._heirs:
            found: dict[str, set[str]] = {}
            for element in self.everyone[side]:
                for base in self.bases(side, element.key) if element.kind == "class" else ():
                    found.setdefault(base, set()).add(element.key)
            self._heirs[side] = found
        return self._heirs[side]

    def bases(self, side: int, cls: str) -> list[str]:
        """The key of each repository class of a class's resolution order, the class first."""
        module, _, name = cls.partition(":")
        order = self.reach[side].hierarchy.mro(rename_scopes.Binding(module, (), name))
        return [f"{base.module}:{'.'.join((*base.scope, base.name))}" for base in order]

    def runs(self, side: int) -> dict[str, dict[str, str]]:
        """Each repository class at a side that unittest runs, or that one it runs derives from -> the tests that run
        its set-up, its own and each subclass's in any module: the py: id of each -> the key of the method it runs, ""
        for a test that is no def of a repository class (`test_x = Other.check`), which no map can list."""
        if side in self._runs:
            return self._runs[side]
        hierarchy = self.reach[side].hierarchy
        runs: dict[str, dict[str, str]] = {}
        for module in sorted(hierarchy.index):
            for statement in hierarchy.index[module].tree.body:
                cls = rename_scopes.Binding(module, (), getattr(statement, "name", ""))
                if not isinstance(statement, ast.ClassDef) or not self.is_test_class(side, cls):
                    continue
                family = [base for base in hierarchy.mro(cls) if not base.scope]
                bodies = [hierarchy.node(base).body for base in family]
                names = {n for body in bodies for n in rename_brings.module_bindings(ast.Module(body, []))}
                ids = [f"py:{module}.{cls.name}.{name}" for name in sorted(names) if name.startswith("test")]
                tests = {test_id: _defining_key(hierarchy, test_id) for test_id in ids}
                for base in family:
                    runs.setdefault(f"{base.module}:{base.name}", {}).update(tests)
        self._runs[side] = runs
        return runs

    def listed_set_up(self, side: int, listed: set[str]) -> set[str]:
        """The classes whose set-up only listed tests run, and their set-up methods: a map lists tests, so a class's
        setUp is listed when every test that runs it is."""
        classes = {cls for cls, tests in self.runs(side).items() if tests and listed.issuperset(tests.values())}
        return classes | {f"{cls}.{name}" for cls in classes for name in SET_UP}

    def unlisted_run(self, side: int, cls: str, listed: set[str]) -> str:
        """The first unlisted test that runs a class's set-up at a side."""
        return next((i for i, key in sorted(self.runs(side).get(cls, {}).items()) if key not in listed), "")


class _Users:
    """Who uses what at one side: what the listed tests and the set-up only they run reach, and what every other element
    does, by a reference or by a name it may look up."""

    def __init__(
        self, sides: _Sides, side: int, listed: set[str], set_up: set[str], unused: Collection[str] = ()
    ) -> None:
        self.sides, self.side, self.listed, self.set_up, self.unused = sides, side, listed, set_up, unused
        self.reach = sides.reach[side]
        everyone = sides.everyone[side]
        headers = [(e.module, part) for e in everyone if e.key in set_up and e.kind == "class" for part in e.parts()]
        methods = {e.key for e in everyone if e.key in set_up and e.kind != "class"}
        self.of_listed = self.reach.from_keys(listed | methods, headers)
        self.others = [e for e in everyone if self._is_other(e)]
        self.of_others = self._reached(self.others)
        self._by_name: dict[str, dict[str, rename_looks.Read]] = {}
        self._used: list[_Element] | None = None  # what users gives, until the others grow
        self.followed: dict[str, rename_looks.Read] = {}  # each member _follow_members finds -> its first reader
        self._follow_members()

    def _reached(self, elements: list[_Element]) -> set[str]:
        return self.reach.from_keys((), [(e.module, part) for e in elements for part in e.parts()])

    def _follow_members(self) -> None:
        """A member runs without a listed test too when one of the others may read it by its name alone, on an instance
        of its class, and what the member calls is theirs then: an override is read so by the base's helper the others
        run on that class, and not by one they run on another. A member so found may read more of them, so this goes
        on until it finds none. A listed test is followed as any other member: one that another test runs hands it
        what it uses."""
        known = {id(e) for e in self.others}
        left = [e for e in self.sides.everyone[self.side] if e.owner and id(e) not in known]
        while left := [e for e in left if e.key not in self.followed and self.of_others.isdisjoint(e.names)]:
            found = {e.key: use for e in left if (use := self.by_name(e)) is not None}
            if not found:
                return
            self.followed |= found
            added = [e for e in left if e.key in found]
            self.others += added
            self.of_others |= self._reached(added)
            self._by_name.clear()
            self._used = None

    def _is_other(self, element: _Element) -> bool:
        """Whether an element runs without a listed test: one that no listed test reaches, and a test, a class or a
        member that unittest itself uses, whatever else uses it too. A test that is no def (`test_x = check`) is one:
        no map can list it."""
        if element.key in self.listed | self.set_up or element.key in self.unused:
            return False
        if element.kind == "test" or not self.of_listed.intersection(element.names):
            return True
        if element.kind == "class":
            return element.key in self.sides.runs(self.side)
        names = [key.rpartition(".")[2] for key in element.names]
        is_run = any(name.startswith("test") or _is_unittest_name(name) for name in names)
        return element.owner in self.sides.runs(self.side) and is_run

    def overridden(self, element: _Element) -> list[str]:
        """The key of each repository method or attribute a class's member overrides."""
        if not element.owner:
            return []
        bases = self.sides.bases(self.side, element.owner)[1:]
        keys = [f"{base}.{key.rpartition('.')[2]}" for base in bases for key in element.names]
        return [key for key in keys if self.reach.nodes(key)]

    def reader(self, element: _Element) -> rename_looks.Read | None:
        """The first of the others, or of what they reach, that refers to what the element binds, or to its class, with
        the line of the reference; one of its own class counts when it refers to the member itself."""
        wanted = {*element.names, element.owner} - {""}
        for user in self.users():
            if user.key in wanted:
                continue
            refers = set(element.names) if element.owner and user.owner == element.owner else wanted
            for part in user.parts():
                for target, line in self.reach.direct(user.module, part):
                    if target in refers:
                        return rename_looks.Read(user.key, line)
        return None

    def runner(self, test: _Element) -> rename_looks.Read | None:
        """The first of the others, or of what they reach, that may run a listed test, with the line: one that refers
        to it, one that hands out its class or an heir of it, and with the class every test it has, and one that may
        look the test up by its name."""
        wanted = {*test.names, *self.heirs(test.owner)}
        for user in self.users():
            for part in user.running() if user.key != test.key else ():
                for target, line in self.reach.handed(user.module, part):
                    if target in wanted:
                        return rename_looks.Read(user.key, line)
        return self.by_name(test)

    def users(self) -> list[_Element]:
        """The others and what they reach, in source order."""
        if self._used is None:
            others = {id(e) for e in self.others}
            everyone = self.sides.everyone[self.side]
            found = [e for e in everyone if id(e) in others or self.of_others.intersection(e.names)]
            self._used = sorted(found, key=lambda e: (e.module, e.node.lineno))
        return self._used

    def heirs(self, cls: str) -> set[str]:
        return self.sides.heirs(self.side).get(cls, {cls})

    def by_name(self, element: _Element, *also: str) -> rename_looks.Read | None:
        """The first element that may read a class's member by its name alone, or by a name it makes, with the line:
        a test or a helper of the class, of one that derives from it, or of one these inherit from holds an instance,
        and each hands it to what it calls; and so does a base of the class. also is another name that counts,
        ANY_IN_PRODUCT where a changed member is asked about."""
        if not element.owner:
            return None
        if element.owner not in self._by_name:
            self._by_name[element.owner] = self._names_read_by_kin(element.owner)
        read = self._by_name[element.owner]
        names = [key.rpartition(".")[2] for key in element.names] + [rename_looks.ANY_NAME]
        names += [rename_looks.ANY_HELPER] if element.kind != "test" else []
        return next((read[name] for name in (*names, *also) if name in read), None)

    def unnamed_use(self, element: _Element, *also: str) -> rename_looks.Read | None:
        """The first of the others that may run or read a class's member without naming it, with the line: as the
        override of a member it reaches, or by its name alone."""
        for key in self.overridden(element):
            if key in self.of_others:
                base = _Element(key, "", "", self.reach.nodes(key)[-1], "member", (key,), key.rpartition(".")[0])
                return self.reader(base) or rename_looks.Read(key, base.node.lineno)
        return self.by_name(element, *also)

    def _names_read_by_kin(self, owner: str) -> dict[str, rename_looks.Read]:
        """Each name that may be read on an instance of a class -> its first reader. A method of the class or of an
        heir holds an instance, and so does a test it inherits and what unittest calls around that; each hands it to
        all it reaches, and to the inherited methods whose names one of these reads. Where the instance itself goes,
        rename_given follows. A base that is no class of the tests, standard or the product's, has an instance in its
        own methods, and may call a member by a name no test shows. One that names the class is not asked: every
        member of the class is reached by it."""
        heirs = self.heirs(owner)
        kin = {base for heir in heirs for base in self.sides.bases(self.side, heir)}
        left = [e for e in self.users() if (e.owner or e.key) in kin]
        read: dict[str, rename_looks.Read] = {}
        looks = self.sides.looks[self.side]
        holding = {function for cls in sorted(kin) for function in looks.class_methods(cls)}

        def holds(element: _Element) -> bool:
            names = {key.rpartition(".")[2] for key in element.names}
            runs = element.kind in ("class", "test") or any(map(_is_unittest_name, names))
            return runs or (element.owner or element.key) in heirs or not names.isdisjoint(read)

        parts: dict[int, tuple[str, ast.AST]] = {}  # a body that runs, by id -> its object's key and the body
        while holders := [e for e in left if holds(e)]:
            left = [e for e in left if not holds(e)]
            for e in holders:
                parts |= {id(part): (e.key, part) for part in e.parts()}
            # a reached class's members are reached too, so of the class itself only what runs as it is made is asked
            reached = [(key, node) for key in sorted(self._reached(holders)) for node in self.reach.nodes(key)]
            for key, node in reached:
                for part in _made_with(node) if isinstance(node, ast.ClassDef) else [node]:
                    parts.setdefault(id(part), (key, part))
            judged = [found for found in parts.values() if rename_reach.is_judged(found[0].partition(":")[0])]
            spread = rename_given.Spread(looks, judged, kin)
            held = {id(part): spread.held(k) for k, (_, part) in enumerate(spread.parts)}
            for key, part in parts.values():
                for name, found in looks.names_read(key, part, holding, held.get(id(part), ())).items():
                    is_own = name == rename_looks.ANY_IN_PRODUCT and key.rpartition(".")[0] in kin
                    read.setdefault(rename_looks.ANY_NAME if is_own else name, found)
            for key, line in sorted(spread.handed):
                read.setdefault(rename_looks.ANY_NAME, rename_looks.Read(key, line, rename_given.HANDS))
        for heir in sorted(heirs):
            runs = self.sides.unlisted_run(self.side, heir, self.listed)
            if runs and (base := self.sides.calling_base(self.side, heir)):
                line = self.reach.nodes(heir)[-1].lineno
                read.setdefault(
                    rename_looks.ANY_HELPER, rename_looks.Read(heir, line, rename_looks.CALLS.format(base=base))
                )
        return read


def _made_with(node: ast.ClassDef) -> list[ast.AST]:
    """The parts of a class that run as it is made, its members apart."""
    return [*_header(node), *(s for s in node.body if not _members([s]))]


def _header(node: ast.ClassDef) -> list[ast.AST]:
    """The parts of a class that run as it is made, its body apart."""
    return [*node.bases, *node.keywords, *node.decorator_list]


def _module_of(path: str) -> str:
    return rename_scopes.module_of_path(path) if path.endswith(".py") else ""


def _dotted(key: str) -> str:
    return key.replace(":", ".", 1)


def _parameters(node: ast.FunctionDef | ast.AsyncFunctionDef) -> str | None:
    """The name of a def's one parameter, None where it has any other."""
    args = node.args
    if args.posonlyargs or args.kwonlyargs or args.vararg or args.kwarg or args.defaults or len(args.args) != 1:
        return None
    return args.args[0].arg


def _is_super_call(statement: ast.stmt, name: str) -> bool:
    """Whether a statement is `super().<name>()`, awaited or not."""
    value = statement.value if isinstance(statement, ast.Expr) else None
    value = value.value if isinstance(value, ast.Await) else value
    if not isinstance(value, ast.Call) or value.args or value.keywords or not isinstance(value.func, ast.Attribute):
        return False
    made = value.func.value
    is_super = isinstance(made, ast.Call) and isinstance(made.func, ast.Name) and made.func.id == "super"
    return is_super and not made.args and not made.keywords and value.func.attr == name


def _looks_up(node: ast.AST) -> bool:
    """Whether a node may find an attribute by a name it is not given as text: getattr, hasattr, setattr or delattr
    with a name that is no string, vars, dir, a __dict__, or operator.attrgetter. A string one names the proof reads."""
    if isinstance(node, ast.Attribute) and node.attr in ("__dict__", "__getattribute__", "attrgetter"):
        return True
    if not isinstance(node, ast.Call) or not isinstance(node.func, ast.Name):
        return False
    if node.func.id in ("vars", "dir", "attrgetter"):
        return True
    named = len(node.args) > 1 and isinstance(node.args[1], ast.Constant) and isinstance(node.args[1].value, str)
    return node.func.id in ("getattr", "hasattr", "setattr", "delattr") and not named


def _is_attribute_of(target: ast.expr, me: str) -> bool:
    return isinstance(target, ast.Attribute) and isinstance(target.value, ast.Name) and target.value.id == me


def _is_plain_value(node: ast.expr) -> bool:
    """Whether making a value does nothing else: a constant, a name read, a container or operation of constants, or
    a builtin maker of constants. An operation on a name may run its class's code, and so may not."""
    if isinstance(node, ast.Constant | ast.Name):
        return True
    if isinstance(node, ast.Tuple | ast.List | ast.Set):
        return all(_is_plain_value(e) for e in node.elts)
    if isinstance(node, ast.Dict):
        return all(k is not None and _is_plain_value(k) for k in node.keys) and all(map(_is_plain_value, node.values))
    if isinstance(node, ast.UnaryOp | ast.BinOp):
        operands = [node.operand] if isinstance(node, ast.UnaryOp) else [node.left, node.right]
        return all(
            isinstance(o, ast.Constant) or (_is_plain_value(o) and not isinstance(o, ast.Name)) for o in operands
        )
    if isinstance(node, ast.Call) and isinstance(node.func, ast.Name) and node.func.id in VALUE_MAKERS:
        return not node.keywords and all(_is_plain_value(a) and not isinstance(a, ast.Name) for a in node.args)
    return False


class _Judge:
    """The compare both kinds share. listed are the listed tests' keys per side (blanked to pass), exempt the keys a
    side may lack."""

    def __init__(
        self, sides: _Sides, listed: tuple[set[str], set[str]], exempt: tuple[set[str], set[str]], kind: str
    ) -> None:
        self.sides, self.listed, self.exempt, self.kind = sides, listed, exempt, kind
        self.keyed = (sides.keyed(0), sides.keyed(1))
        self.is_change = kind == "body change"
        self.set_up = [sides.listed_set_up(side, listed[side]) for side in (0, 1)]
        self.unused = self._unused()
        self.set_ups_gone = self._set_ups_gone()
        free = {key for key, why in self.set_ups_gone.items() if not why}
        unused: tuple[set[str], set[str]] = (self.unused | free, set())
        self.users = [_Users(sides, side, listed[side], self.set_up[side], unused[side]) for side in (0, 1)]
        self.gone = self._gone_classes()
        self.refused: list[str] = []
        self.differ: list[str] = []
        self.accepted: dict[str, int] = {}  # each helper that may change -> the side it was judged at
        self.reported: set[str] = set()
        self._runs_it: dict[tuple[int, str], list[str]] = {}  # a side and a user -> _tests_of

    def _unused(self) -> set[str]:
        """The helpers of the before side's test code that the after side lacks and that nothing which stays, and no
        listed test, refers to: they go with any map. A class that unittest runs is none, nor a member of one that
        unittest or Python uses by its name alone (a setUp runs for each of its tests though nothing names it)."""
        runs = self.sides.runs(0)
        gone = [e for e in self.sides.everyone[0] if rename_reach.is_judged(e.module) and e.key in self.keyed[0]]
        gone = [e for e in gone if e.names and e.kind != "test" and e.key not in self.keyed[1] and e.key not in runs]
        gone = [
            e for e in gone if not (e.owner in runs and any(_is_unittest_name(k.rpartition(".")[2]) for k in e.names))
        ]
        gone = [e for e in gone if not any(self.sides.reach[1].nodes(name) for name in e.names)]
        if not gone:
            return set()
        left = {id(e) for e in self.sides.everyone[0]} - {id(e) for e in gone}
        stays = [(e.module, part) for e in self.sides.everyone[0] if id(e) in left for part in e.parts()]
        used = self.sides.reach[0].from_keys((), stays)
        return {e.key for e in gone if used.isdisjoint(e.names)}

    def _set_ups_gone(self) -> dict[str, str]:
        """Each set-up the before side's class that stays has and the after side's lacks -> why its removal may change
        what an unlisted test of the class reads, "" where the proof shows it cannot."""
        runs = self.sides.runs(0)
        found: dict[str, str] = {}
        for key, elements in self.keyed[0].items():
            element = elements[-1]
            name = key.rpartition(".")[2]
            if key in self.keyed[1] or element.owner not in self.keyed[1] or element.owner not in runs:
                continue
            if key in self.set_up[0]:
                continue  # only listed tests ran it, and it goes with them
            if name in SET_UP_NAMES and element.kind == "member" and len(elements) == 1:
                found[key] = self._set_up_effect(element, name)
        return found

    def _set_up_effect(self, element: _Element, name: str) -> str:
        """Why a set-up's removal may change what an unlisted test reads, "" where it cannot: what runs in its place
        is unittest's empty set-up, or the base's that it called first and that still runs; it only binds values made
        with no effect on its first parameter, or runs another class's set-up that does so; it binds no name unittest
        reads; and nothing its class, their bases and heirs, or what they reach reads a name it bound. A read through
        getattr, vars, __dict__ or a name in a string the testreach rule refuses before the proof runs."""
        node = element.node
        method = isinstance(node, ast.FunctionDef | ast.AsyncFunctionDef)
        class_method = method and [ast.unparse(d) for d in node.decorator_list] == ["classmethod"]
        if not method or (node.decorator_list and not class_method) or _parameters(node) is None:
            return "it is no plain method of one parameter"
        me = _parameters(node)
        body = _strip_docstring(node.body)
        calls_base = bool(body) and _is_super_call(body[0], name)
        bound: list[str] = []
        if why := self._binds_only(element.module, body[1:] if calls_base else body, me, bound, 0):
            return why
        if not calls_base and (why := self._in_its_place(element.owner, name)):
            return why
        if unittest_reads := sorted(n for n in bound if n in UNITTEST_NAMES or n.startswith("_")):
            return f"it binds {', '.join(unittest_reads)}, which unittest may read"
        if why := self._binding_runs(element.owner, bound):
            return why
        for side in (0, 1):
            if why := self._reader_of(side, element, set(bound)):
                return why
        return ""

    def _binding_runs(self, owner: str, bound: list[str]) -> str:
        """What may run as the set-up binds a name on an instance or the class, as a line; "" for nothing: a class of
        the family that binds the name itself (a property, a descriptor) or a hook on binding, or is made by a
        metaclass or with keywords."""
        family = set(self.sides.bases(0, owner)) | self.sides.heirs(0).get(owner, set())
        hooks = ("__setattr__", "__delattr__", "__getattr__", "__getattribute__", "__slots__")
        for cls in sorted(family):
            for name in (*sorted(set(bound)), *hooks):
                if f"{cls}.{name}" in self.keyed[0]:
                    return f"{_dotted(cls)}.{name} is bound by a class it binds on, and binding may run it"
            for node in self.sides.reach[0].nodes(cls):
                if isinstance(node, ast.ClassDef) and node.keywords:
                    return f"{_dotted(cls)} is made with {ast.unparse(node.keywords[0])}"
        return ""

    def _binds_only(self, module: str, body: list[ast.stmt], me: str, bound: list[str], depth: int) -> str:
        """Why a body does more than bind values made with no effect as attributes of me, or run another repository
        class's method of one parameter, given me, that does only so; "" where it does no more. bound gets each name."""
        for statement in body:
            if isinstance(statement, ast.Pass):
                continue
            if isinstance(statement, ast.Assign | ast.AnnAssign) and statement.value is not None:
                targets = statement.targets if isinstance(statement, ast.Assign) else [statement.target]
                if not all(_is_attribute_of(target, me) for target in targets):
                    return f"it runs `{ast.unparse(statement)}`"
                if not _is_plain_value(statement.value):
                    return f"it binds a value that may do something: `{ast.unparse(statement.value)}`"
                bound += [target.attr for target in targets if isinstance(target, ast.Attribute)]
                continue
            call = statement.value if isinstance(statement, ast.Expr) else None
            callee = self._called_method(module, call, me) if isinstance(call, ast.Call) and depth < 3 else None
            if callee is None:
                return f"it runs `{ast.unparse(statement)}`"
            target, node = callee
            if why := self._binds_only(target, _strip_docstring(node.body), _parameters(node) or "", bound, depth + 1):
                return f"it runs {ast.unparse(call.func)}, and {why}"
        return ""

    def _called_method(self, module: str, call: ast.Call, me: str) -> tuple[str, ast.FunctionDef] | None:
        """The module and def of `Class.method(me)` where Class is a repository class whose body defines method as a
        plain def of one parameter; None for any other call."""
        if call.keywords or len(call.args) != 1 or not (isinstance(call.args[0], ast.Name) and call.args[0].id == me):
            return None
        if not isinstance(call.func, ast.Attribute) or not isinstance(call.func.value, ast.Name):
            return None
        # the class the name resolves to, and the member of it the attribute names
        targets = {target for target, _ in self.sides.reach[0].direct(module, call.func)}
        members = [t for t in targets if t.rpartition(".")[2] == call.func.attr and t.rpartition(".")[0] in targets]
        nodes = [n for member in members for n in self.sides.reach[0].nodes(member)]
        if len(members) != 1 or len(nodes) != 1:
            return None
        node = nodes[0]
        if not isinstance(node, ast.FunctionDef) or node.decorator_list or _parameters(node) is None:
            return None
        return members[0].partition(":")[0], node

    def _in_its_place(self, owner: str, name: str) -> str:
        """What runs in a removed set-up's place that it did not run first, as a line; "" where that is unittest's
        empty one."""
        for cls in self.sides.bases(0, owner)[1:]:
            if f"{cls}.{name}" in self.keyed[0]:
                return f"it does not call super().{name}() first, and {_dotted(cls)}.{name} runs in its place"
        module, _, cls_name = owner.partition(":")
        for base, found in self.sides.outside_bases(0, rename_scopes.Binding(module, (), cls_name)):
            if found not in EMPTY_SET_UPS:
                return f"it does not call super().{name}() first, and {ast.unparse(base)}'s may run in its place"
        return ""

    def _reader_of(self, side: int, element: _Element, bound: set[str]) -> str:
        """The first element of the class's bases and heirs, of what refers to one of them, or of what they reach,
        that reads or deletes a name the set-up bound, by an attribute of any value, names it in a string or looks
        names up, with the line; "" for none. The removed set-up and listed tests do not count: a listed test may
        change."""
        family = set(self.sides.bases(side, element.owner)) | self.sides.heirs(side).get(element.owner, set())
        skip = {element.key} | self.listed[side]
        everyone = self.sides.everyone[side]
        reach = self.sides.reach[side]
        refers = {id(e) for e in everyone if any(t in family for p in e.parts() for t, _ in reach.direct(e.module, p))}
        roots = [e for e in everyone if (e.key in family or e.owner in family or id(e) in refers) and e.key not in skip]
        reached = reach.from_keys((), [(e.module, part) for e in roots for part in e.parts()])
        rooted = {id(e) for e in roots}
        users = [e for e in everyone if e.key not in skip and (id(e) in rooted or reached.intersection(e.names))]
        words = re.compile("|".join(rf"\b{re.escape(name)}\b" for name in sorted(bound))) if bound else None
        for user in sorted(users, key=lambda e: (e.module, e.node.lineno)):
            for part in user.parts():
                for node in ast.walk(part):
                    place = f"({self.sides.paths[user.module]}:{getattr(node, 'lineno', 0)})"
                    if isinstance(node, ast.Attribute) and node.attr in bound and not isinstance(node.ctx, ast.Store):
                        return f"{_dotted(user.key)} reads {node.attr} {place}"
                    is_text = isinstance(node, ast.Constant) and isinstance(node.value, str)
                    if is_text and words is not None and (found := words.search(node.value)):
                        return f"{_dotted(user.key)} names {found.group()} in a string {place}"
                    if _looks_up(node):
                        return f"{_dotted(user.key)} looks a name up {place}"
        return ""

    def goes_with(self, test: str) -> set[str]:
        """The helpers that may go with a removed test: what it reaches, and, where every test that runs its class's
        set-up goes, what that set-up and the class's header reach, and the class with its members."""
        reach, owner = self.sides.reach[0], test.rpartition(".")[0]
        family = [cls for cls in self.sides.bases(0, owner) if cls in self.set_up[0]]
        headers = [(cls.partition(":")[0], p) for cls in family for n in reach.nodes(cls) for p in _header(n)]
        found = reach.from_keys({test, *(f"{cls}.{name}" for cls in family for name in SET_UP)}, headers)
        own = {key for key in self.accepted if key.rpartition(".")[0] in self.gone.intersection(family)}
        return found | own | self.gone.intersection(family)

    def _gone_classes(self) -> set[str]:
        """The classes of the before side that go with their tests: every test that runs their set-up is listed, and
        nothing else refers to them. What their bodies hold goes too."""
        users = self.users[0]
        gone = self.sides.listed_set_up(0, self.listed[0]) & self.keyed[0].keys() - self.keyed[1].keys()
        return {key for key in gone if key not in users.of_others and self.keyed[0][key][0].kind == "class"}

    def judge(self) -> None:
        for key in sorted(self.keyed[0].keys() | self.keyed[1].keys()):
            old, new = self.keyed[0].get(key, []), self.keyed[1].get(key, [])
            if [e.dump for e in old] == [e.dump for e in new]:
                continue
            if beside := next(filter(None, map(_bound_beside, (*old, *new))), []):
                self._differs(key, f"{_dotted(key)} differs and binds {', '.join(beside)} beside its own name")
            elif (old or key not in self.exempt[1]) and (new or key not in self.exempt[0]):
                self._changed(key, old, new)
        for key in sorted(self.listed[0] | self.listed[1]):
            self._listed_changed(key, *(self.keyed[side].get(key, []) for side in (0, 1)))

    def _listed_changed(self, key: str, old: list[_Element], new: list[_Element]) -> None:
        """A listed test is a helper of each test that runs it: one that is not listed changes with it."""
        if [_dump(e.node) for e in old] == [_dump(e.node) for e in new]:
            return
        for side, at in enumerate((old, new)):
            if at and (found := self.users[side].runner(at[-1])) is not None:
                self.differ.append(f"{_dotted(key)} changes and {self._use(side, found, 'run')}")
                return

    def helpers(self) -> list[str]:
        """The line of each helper a body change takes with its listed tests, which a reviewer reads."""
        return [self.helper_line(key, "listed") for key in sorted(self.accepted)]

    def helper_line(self, key: str, tests: str) -> str:
        old, new = self.keyed[0].get(key), self.keyed[1].get(key)
        element = (new or old)[-1]
        verb = "changed" if old and new else "added" if new else "removed"
        if key in self.set_ups_gone:
            return f"{element.module}: {element.label} {verb}; no unlisted test reads what it set"
        why = "nothing uses it" if key in self.unused else f"only {tests} tests reach it"
        return f"{element.module}: {element.label} {verb}; {why}"

    def _differs(self, key: str, line: str) -> None:
        self.reported.add(key)
        self.differ.append(line)

    def _changed(self, key: str, old: list[_Element], new: list[_Element]) -> None:
        element = (new or old)[-1]
        module = element.module
        one_sided = module not in self.sides.elements[0] or module not in self.sides.elements[1]
        side = 0 if module in self.sides.elements[0] else 1
        if element.kind == "import" and one_sided:
            for name in self.sides.brings[side].bringing(module):
                self._differs(key, f"{module}: import {name} may bring tests")
            return
        if element.kind in ("import", "statement"):
            # keyed by position: in a module at both sides the order check judges them; a module on one side only may
            # hold any import that brings no test, and a statement that does nothing as it loads
            borrowed = self.sides.brings[side].imported(module)
            if element.kind == "statement" and one_sided and not rename_reach.does_nothing(element.node, borrowed):
                self._differs(key, f"{module}: {element.label} differs")
            return
        if element.kind == "class statement":
            if element.owner in self.gone:
                self.accepted[key] = 0
            elif one_sided:
                self._differs(key, f"{module}: {element.label} differs")
            return
        if any(e.kind == "test" for e in (*old, *new)):
            self.reported.add(key)
            if self.is_change and key not in self.listed[0] | self.listed[1]:
                self.differ.append(f"{module}: {element.label} differs and changed does not list it")
            elif old and new:
                self.differ.append(f"{module}: {element.label} differs")
            return
        judged = [side for side, at in ((0, old), (1, new)) if at]
        if self._is_harness(element, judged) and self.set_ups_gone.get(key) == "":
            self.accepted[key] = 0
        elif self._is_harness(element, judged) and key in self.set_ups_gone:
            why = self.set_ups_gone[key]
            self.refused.append(
                f"{module}: {element.label} is harness; a {self.kind} takes it only where nothing an unlisted test "
                f"reads changes, and {why}"
            )
        elif self._is_harness(element, judged):
            self.refused.append(f"{module}: {element.label} is harness; a {self.kind} does not change it")
        elif why := self._objection(element, judged):
            self._differs(key, why)
        else:
            self.accepted[key] = judged[0]

    def _is_harness(self, element: _Element, judged: list[int]) -> bool:
        """Whether a member is unittest's own name on a test class: its calls show in no test's text. A class's set-up
        is not, when every test that runs it is listed, and a class that goes takes its own. A module has none: the
        reach rule refuses it on both sides."""
        name = element.key.rpartition(".")[2]
        if not element.owner or element.owner not in self.keyed[1] or not _is_unittest_name(name):
            return False
        return any(element.owner in self.sides.runs(side) and element.key not in self.set_up[side] for side in judged)

    def _objection(self, element: _Element, judged: list[int]) -> str:
        """Why a changed helper may not change with the listed tests, "" when it may: an element only the listed tests
        reach, by nothing else's reference, override or look-up by name."""
        plain = f"{element.module}: {element.label} differs"
        key = _dotted(element.key)
        if any(self.sides.is_rebound(side, element) for side in (0, 1)):
            return f"{key} differs and its name is bound more than once"
        if element.owner in self.gone or element.key in self.gone:
            return ""
        if element.owner and any(name.rpartition(".")[2].startswith("test") for name in element.names):
            return f"{key} differs and a test is a def"
        for side in judged if element.kind == "class" else []:
            runs = self.sides.runs(side)
            if element.key in runs and element.key not in self.set_up[side]:
                unlisted = self.sides.unlisted_run(side, element.key, self.listed[side])
                return f"{key} differs and {unlisted or 'no listed test'} runs in it; list every test it changes"
        if not self.is_change and judged != [0]:
            return plain  # a removal takes a helper away, and changes none
        for side in judged:
            if why := self._used_by(element, side):
                return why if self.is_change else plain
        if element.key not in self.unused and not any(self._is_of_listed(element, side) for side in judged):
            return f"{key} differs and no listed test reaches it" if self.is_change else plain
        return ""

    def _is_of_listed(self, element: _Element, side: int) -> bool:
        users = self.users[side]
        reached = {*element.names, *users.overridden(element)}
        return element.key in self.set_up[side] or not users.of_listed.isdisjoint(reached)

    def _used_by(self, element: _Element, side: int) -> str:
        """The use of a helper by an element no listed test stands for, as a line; "" when the side has none."""
        users = self.users[side]
        key, found = _dotted(element.key), None
        if not users.of_others.isdisjoint(element.names):
            found = users.reader(element)
        elif (found := users.unnamed_use(element, rename_looks.ANY_IN_PRODUCT)) is None:
            return ""
        if found is None:
            return f"{element.module}: {element.label} differs"
        return f"{key} differs and {self._use(side, found, 'read')}"

    def _use(self, side: int, found: rename_looks.Read, does: str) -> str:
        """Who uses what changes, where, and what to list. One that only looks a name up may run or read (does) the
        thing, and says what it does instead."""
        user, member = found.user, found.user.rpartition(".")[2]
        place = f"{_dotted(user)} ({self._place(found)})"
        if found.does:
            tests = self._tests_of(side, user)
            listed = ", ".join(tests[:3]) + (f" and {len(tests) - 3} more" if len(tests) > 3 else "")
            return f"{place} may {does} it: it {found.does}; list {listed or f'the tests that run {_dotted(user)}'}"
        run = self.sides.unlisted_run(side, user.rpartition(".")[0] if member in SET_UP else user, self.listed[side])
        runs = f", which {run} runs" if run else ""
        if (reader := self.users[side].followed.get(user)) and not run:
            runs = f", which {_dotted(reader.user)} ({self._place(reader)}) may read"
        return f"is used by {place}{runs}; list every test it changes"

    def _place(self, found: rename_looks.Read) -> str:
        return f"{self.sides.paths[found.user.partition(':')[0]]}:{found.line}"

    def _tests_of(self, side: int, user: str) -> list[str]:
        """The id of each unlisted test that runs a user: the test itself, one that reaches it, or whose set-up is it
        or reaches it, and each test of a class."""
        if (side, user) not in self._runs_it:
            reach, found = self.sides.reach[side], []
            for cls, tests in self.sides.runs(side).items():
                set_up = [f"{base}.{name}" for base in self.sides.bases(side, cls) for name in SET_UP]
                is_around = user in {cls, *set_up, *reach.from_keys(set_up)}
                own = {i: key for i, key in tests.items() if key and i.startswith(f"{_key_id(cls)}.")}
                unlisted = {i: key for i, key in own.items() if key not in self.listed[side]}
                found += [i for i, key in unlisted.items() if is_around or user in {key, *reach.from_keys({key})}]
            self._runs_it[side, user] = sorted(found)
        return self._runs_it[side, user]


def _import_names(statement: ast.Import | ast.ImportFrom) -> list[str]:
    """The names an import statement binds, in its order."""
    return [(alias.asname or alias.name).partition(".")[0] for alias in statement.names]


def _without_unused_imports(
    elements: list[_Element], after: ast.Module, module: str, is_free: Callable[[str], bool]
) -> tuple[list[tuple[str, str]], list[str]]:
    """A before side's elements as (label, text) with every imported name that the module neither imports nor uses at
    the after side, and that may go (is_free), taken out of its import (the whole statement when it binds no other
    name), and the printed line of each name taken out."""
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
        dropped = [n for n in names if n not in imported_after and n not in used_after and is_free(n)]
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


def _occurs(node: ast.AST, name: str) -> bool:
    """Whether a node names name as a variable: reads, binds, declares or takes it as a parameter (an import's alias
    and a call's keyword are not variables)."""
    if isinstance(node, (ast.alias, ast.keyword)):
        return False
    if isinstance(node, (ast.Global, ast.Nonlocal)):
        return name in node.names
    return any(getattr(node, field, None) == name for field in ("id", "arg", "name", "rest"))


FUNCTION_SCOPES = (ast.FunctionDef, ast.AsyncFunctionDef, ast.Lambda)
COMPREHENSIONS = (ast.ListComp, ast.SetComp, ast.DictComp, ast.GeneratorExp)
TYPE_PARAMS = (ast.TypeVar, ast.ParamSpec, ast.TypeVarTuple)


def _function_parts(node: ast.FunctionDef | ast.AsyncFunctionDef | ast.Lambda) -> tuple[list[ast.arg], list[ast.AST]]:
    """What of a function is its own scope's: its parameters and its body, not its decorators, defaults or annotations,
    which are read in the scope around it; (parameters, body)."""
    params = [*node.args.posonlyargs, *node.args.args, *node.args.kwonlyargs, node.args.vararg, node.args.kwarg]
    body = node.body if isinstance(node.body, list) else [node.body]
    return [p for p in params if p is not None], body


def _around(node: ast.AST) -> list[ast.AST]:
    """What of a nested function, lambda or class runs in the scope around it: its decorators, defaults and bases. A
    comprehension's variables are its own, so none of it is (a walrus in it would bind around it; leaving it out only
    finds fewer bindings)."""
    if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.Lambda)):
        defaults = [*node.args.defaults, *(d for d in node.args.kw_defaults if d is not None)]
        return [*getattr(node, "decorator_list", []), *defaults]
    if isinstance(node, ast.ClassDef):
        return [*node.decorator_list, *node.bases, *node.keywords]
    return []


def _own_scope(parts: list[ast.AST]) -> Iterator[ast.AST]:
    """The nodes of one scope's own code from its parts on: a nested function, lambda or class shows only its name
    and what runs around it, a comprehension and a type parameter nothing."""
    stack = list(parts)
    while stack:
        node = stack.pop()
        if isinstance(node, (*COMPREHENSIONS, *TYPE_PARAMS)):
            continue
        yield node
        if isinstance(node, (*FUNCTION_SCOPES, ast.ClassDef)):
            stack += _around(node)
        else:
            stack += ast.iter_child_nodes(node)


def _declares(parts: list[ast.AST], name: str) -> bool:
    return any(isinstance(n, (ast.Global, ast.Nonlocal)) and name in n.names for n in _own_scope(parts))


def _binds(parts: list[ast.AST], name: str) -> bool:
    """Whether a scope's own code binds name: an assignment, a def or class, an import, a loop's, a with's, an
    except's or a pattern's target, or a del."""
    for node in _own_scope(parts):
        if isinstance(node, ast.alias) and (node.asname or node.name).partition(".")[0] == name:
            return True
        is_read = isinstance(node, ast.Name) and isinstance(node.ctx, ast.Load)
        if _occurs(node, name) and not is_read and not isinstance(node, (ast.Global, ast.Nonlocal)):
            return True
    return False


def _functions_own(tree: ast.Module, name: str) -> set[int]:
    """The nodes (by id) where name is a function's own local, never the module's: the parameters and body of each
    function or lambda that binds it and declares it neither global nor nonlocal, with what is nested in them, but a
    nested function or class that declares it global."""
    own: set[int] = set()
    for function in ast.walk(tree):
        if not isinstance(function, FUNCTION_SCOPES):
            continue
        params, body = _function_parts(function)
        if _declares(body, name) or not (any(p.arg == name for p in params) or _binds(body, name)):
            continue
        own.update(id(p) for p in params)  # a parameter's annotation is read around the function
        stack = list(body)
        while stack:
            node = stack.pop()
            if isinstance(node, DEFINITIONS) and any(
                isinstance(n, ast.Global) and name in n.names for n in _own_scope(node.body)
            ):
                # its body reads and binds the module's name; what runs around it is still the function's
                stack += _around(node)
                own.add(id(node))
                continue
            own.add(id(node))
            stack += ast.iter_child_nodes(node)
    return own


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


def _added_imports(
    sides: _Sides, module: str, changed: Collection[str]
) -> tuple[dict[str, tuple[str, ...]], list[str]]:
    """The names a body change adds to a module's imports, by the after side's import element: each a name the module
    did not bind before, no builtin and no name unittest reads on a class (setUp…, tearDown…), bound at the after
    side by that import alone, bringing no test (rename_brings), and only read, every read inside a changed body
    (_changed_regions); and the printed line of each."""
    before_bound = set(rename_brings.module_bindings(sides.index[0][module].tree))
    tree = sides.index[1][module].tree
    after_bound = rename_brings.module_bindings(tree)
    regions = _changed_regions(sides, module, changed)

    def only_changed_bodies_read(name: str, statement: ast.Import | ast.ImportFrom) -> bool:
        """Whether name is read, and only read, only in changed bodies: a body that binds it again (an assignment, a
        parameter, a def or class, an import, a comprehension or except target, a global) would read its own binding,
        leaving the module's import unread. Where a function binds it as its own local, what that function
        holds reads and binds the local, never the import, so it is no occurrence."""
        own = {id(alias) for alias in statement.names} | _functions_own(tree, name)
        found = [
            node
            for node in ast.walk(tree)
            if id(node) not in own
            and (
                _occurs(node, name)
                or (isinstance(node, ast.alias) and (node.asname or node.name).partition(".")[0] == name)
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
            and not name.startswith(("setUp", "tearDown"))
            and name not in before_bound
            and name not in BUILTIN_NAMES
            and after_bound.count(name) == 1
            and sides.brings[1].no_test(module, node, alias)
            and not sides.brings[1].is_standard_test_class(node, alias)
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
            lambda name, module=module: rename_reach.is_judged(module) and sides.brings[0].name_is_free(module, name),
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
    judge = _Judge(sides, (listed, set()), (listed, set()), "removal")
    judge.judge()
    if judge.refused:
        return judge.refused, [], [], 0, 0, 0
    differ += judge.differ
    listed_ids = {entry.id for entry in rmap.removed}
    for module in modules:
        for test_id in sorted(_test_ids(before_index, module) - _test_ids(after_index, module) - listed_ids):
            differ.append(f"{test_id} is removed and the map does not list it")
    order_differ, dropped = _order_differences(
        sides, listed | set(judge.accepted) | judge.reported | still, first_difference
    )
    differ += order_differ
    printed = []
    alone = set(judge.accepted)  # the helpers that no removed test takes along
    for entry in rmap.removed:
        taken = judge.goes_with(keys[entry.id]).intersection(judge.accepted) - judge.set_ups_gone.keys()
        printed += [f"removed with {entry.id}: {_dotted(helper)}" for helper in sorted(taken)]
        alone -= taken
    printed += [judge.helper_line(key, "removed") for key in sorted(alone)]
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
        if rename_map.starts_a_package(path, before, after):
            continue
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
    judge = _Judge(sides, listed, listed, "body change")
    judge.judge()
    if judge.refused:
        return judge.refused, [], [], 0, 0, 0
    differ = unlisted_runs + judge.differ
    order_differ, dropped = _order_differences(
        sides,
        (keys[0] ^ keys[1]) | set(judge.accepted) | judge.reported,
        first_difference,
        keys[1] | set(judge.accepted),
    )
    differ += order_differ
    statements = sum(len(elements) for elements in sides.elements[1].values())
    return [], _unique(differ), judge.helpers() + dropped, len(modules), statements, len(rmap.changed)


def _unique(lines: list[str]) -> list[str]:
    seen: set[str] = set()
    return [line for line in lines if not (line in seen or seen.add(line))]
