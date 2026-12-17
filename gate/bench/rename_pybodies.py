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

from gate.bench import rename_brings, rename_map, rename_reach, rename_scopes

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


# No member has either name, so no string in the source can be taken for one: a name that test code computes, and one
# that product code does, which holds a test's instance only when a test hands it over.
ANY_NAME, ANY_IN_PRODUCT = "", "*"
_WORD = re.compile(r"\w+")


# What gives the class of an object, or every name it has, and what a case of unittest runs: whoever reads one may run
# any test of the class.
HANDS_OUT = frozenset(
    {"__class__", "__dict__", "__init__", "__self__", "__self_class__", "__thisclass__", "_testMethodName"}
)
ABOVE = frozenset({"__base__", "__bases__", "__mro__", "mro"})  # read on a class, each gives classes
TAKES_A_CLASS = frozenset({"assertEqual", "assertIn", "assertIs", "assertIsInstance", "assertIsNot", "assertNotEqual"})


def _looked_at(node: ast.AST) -> set[int]:
    """The expressions inside a node (by id) that go no further than their place: a class a name or a text is read on,
    one that is compared, asserted on or put in a text, an annotation, and the `__init__` one `__init__` calls."""
    found: set[int] = set()
    for inner in ast.walk(node):
        match inner:
            case ast.Attribute(value=value, attr=attr) if attr not in ABOVE:
                found.add(id(value))
            case ast.FormattedValue(value=value):
                found.add(id(value))
            case ast.Compare(left=left, comparators=comparators):
                found.update(map(id, (left, *comparators)))
            case ast.Call(func=ast.Attribute(attr=name) | ast.Name(id=name), args=arguments) if (
                name in TAKES_A_CLASS or name in ("isinstance", "issubclass")
            ):
                found.update(map(id, arguments))
            case ast.Call(func=ast.Name(id="type") as function, args=[_]):
                found.add(id(function))
            case ast.arg(annotation=ast.expr() as note) | ast.AnnAssign(annotation=note):
                found.update(map(id, ast.walk(note)))
        if isinstance(inner, (ast.FunctionDef, ast.AsyncFunctionDef)):
            found.update(map(id, ast.walk(inner.returns)) if inner.returns is not None else ())
            if inner.name == "__init__":
                found |= {id(n) for n in ast.walk(inner) if isinstance(n, ast.Attribute) and n.attr == "__init__"}
    return found


def _class_names(node: ast.AST) -> set[str]:
    """The names that hold the class itself in a member of it: `cls`, and a class method's first parameter."""
    names = {"cls"}
    for inner in ast.walk(node):
        if isinstance(inner, (ast.FunctionDef, ast.AsyncFunctionDef)) and any(
            isinstance(decorator, ast.Name) and decorator.id == "classmethod" for decorator in inner.decorator_list
        ):
            names.update(argument.arg for argument in (*inner.args.posonlyargs, *inner.args.args)[:1])
    return names


def _names_read(node: ast.AST, is_test: bool, classes: Collection[str] = ()) -> dict[str, int]:
    """Each name a node may read on an object whose class the proof does not follow, with its line: an attribute's, a
    class pattern's, one that a string spells (`getattr(self, "verify")`, `"{0.want}".format(self)`), and ANY_NAME for
    a name that is computed and for a read of every name an object has (ANY_IN_PRODUCT in product code). In test code
    an object's class as a value is one too: called with a test's name, `type(self)(name)`, it makes the case that
    runs that test. classes are the names that hold the class itself."""
    found: dict[str, int] = {}
    looked_at = _looked_at(node) if is_test else set()
    any_name = ANY_NAME if is_test else ANY_IN_PRODUCT
    hands_out = HANDS_OUT if is_test else {"__dict__"}
    for inner in ast.walk(node):
        names: list[str] = []
        match inner:
            case ast.Attribute(attr=attr):
                is_kept = attr in ("__class__", "__init__") and id(inner) in looked_at
                names = [any_name if attr in hands_out and not is_kept else attr]
            case ast.MatchClass(kwd_attrs=attributes):
                names = attributes
            case ast.Constant(value=str() as text):
                names = _WORD.findall(text) if "{" in text else [text] if text.isidentifier() else []
            case ast.Call(func=ast.Name(id="vars" | "dir")):
                names = [any_name]
            case ast.Call(func=ast.Name(id="getattr" | "hasattr" | "setattr"), args=[_, name, *_]):
                names = [] if isinstance(name, ast.Constant) and name.value not in hands_out else [any_name]
            case ast.Call(func=ast.Name(id="type"), args=[_]) if is_test and id(inner) not in looked_at:
                names = [any_name]
            case ast.Name(id=name, ctx=ast.Load()) if is_test and id(inner) not in looked_at:
                names = [any_name] if name in ("type", "__class__", *classes) else []
        for name in names:
            found.setdefault(name, getattr(inner, "lineno", getattr(node, "lineno", 1)))
    return found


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
        hierarchy = self.reach[side].hierarchy
        for owner in hierarchy.mro(cls):
            node = hierarchy.node(owner)
            for base in node.bases if node is not None else []:
                base = base.value if isinstance(base, ast.Subscript) else base
                if hierarchy.base_class(owner.module, base) is not None:
                    continue
                found = self.brings[side]._named_outside(owner.module, base)
                known = found is not None and isinstance(found[0], type)
                if not known or issubclass(found[0], unittest.TestCase):
                    return True
        return False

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

    def __init__(self, sides: _Sides, side: int, listed: set[str], set_up: set[str]) -> None:
        self.sides, self.side, self.listed, self.set_up = sides, side, listed, set_up
        self.reach = sides.reach[side]
        everyone = sides.everyone[side]
        headers = [(e.module, part) for e in everyone if e.key in set_up and e.kind == "class" for part in e.parts()]
        methods = {e.key for e in everyone if e.key in set_up and e.kind != "class"}
        self.of_listed = self.reach.from_keys(listed | methods, headers)
        self.others = [e for e in everyone if self._is_other(e)]
        self.of_others = self._reached(self.others)
        self._by_name: dict[str, dict[str, tuple[str, int]]] = {}
        self._used: list[_Element] | None = None  # what users gives, until the others grow
        self.followed: dict[str, tuple[str, int]] = {}  # each member _follow_members finds -> its first reader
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
        if element.key in self.listed | self.set_up:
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

    def reader(self, element: _Element) -> tuple[str, int] | None:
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
                        return user.key, line
        return None

    def runner(self, test: _Element) -> tuple[str, int] | None:
        """The first of the others, or of what they reach, that may run a listed test, with the line: one that refers
        to it, one that hands out its class or an heir of it, and with the class every test it has, and one that may
        look the test up by its name."""
        wanted = {*test.names, *self.heirs(test.owner)}
        for user in self.users():
            for part in user.running() if user.key != test.key else ():
                for target, line in self.reach.handed(user.module, part):
                    if target in wanted:
                        return user.key, line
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

    def by_name(self, element: _Element, *also: str) -> tuple[str, int] | None:
        """The first element that may read a class's member by its name alone, or by a name it computes, with the line:
        a test or a helper of the class, of one that derives from it, or of one these inherit from holds an instance,
        and each hands it to what it calls. also is another name that counts, ANY_IN_PRODUCT where a changed member is
        asked about."""
        if not element.owner:
            return None
        if element.owner not in self._by_name:
            self._by_name[element.owner] = self._names_read_by_kin(element.owner)
        read = self._by_name[element.owner]
        names = [key.rpartition(".")[2] for key in element.names]
        return next((read[name] for name in (*names, ANY_NAME, *also) if name in read), None)

    def unnamed_use(self, element: _Element, *also: str) -> tuple[str, int] | None:
        """The first of the others that may run or read a class's member without naming it, with the line: as the
        override of a member it reaches, or by its name alone."""
        for key in self.overridden(element):
            if key in self.of_others:
                base = _Element(key, "", "", self.reach.nodes(key)[-1], "member", (key,), key.rpartition(".")[0])
                return self.reader(base) or (key, base.node.lineno)
        return self.by_name(element, *also)

    def _names_read_by_kin(self, owner: str) -> dict[str, tuple[str, int]]:
        """Each name that may be read on an instance of a class -> its first reader. A method of the class or of an
        heir holds an instance, and so does a test it inherits and what unittest calls around that; each hands it to
        all it reaches, and to the inherited methods whose names one of these reads. One that names the class is not
        asked: every member of the class is reached by it."""
        heirs = self.heirs(owner)
        kin = {base for heir in heirs for base in self.sides.bases(self.side, heir)}
        left = [e for e in self.users() if (e.owner or e.key) in kin]
        read: dict[str, tuple[str, int]] = {}

        def holds(element: _Element) -> bool:
            names = {key.rpartition(".")[2] for key in element.names}
            runs = element.kind in ("class", "test") or any(map(_is_unittest_name, names))
            return runs or (element.owner or element.key) in heirs or not names.isdisjoint(read)

        while holders := [e for e in left if holds(e)]:
            left = [e for e in left if not holds(e)]
            parts = [(e.key, part) for e in holders for part in e.parts()]
            # a reached class's members are reached too: what one of them reads is named by it, not by the class
            reached = [(key, node) for key in sorted(self._reached(holders)) for node in self.reach.nodes(key)]
            parts += sorted(reached, key=lambda found: isinstance(found[1], ast.ClassDef))
            for key, part in parts:
                module, is_kin = key.partition(":")[0], key.rpartition(".")[0] in kin
                is_test = rename_reach.is_judged(module)
                for found, line in _names_read(part, is_test, _class_names(part) if is_kin else ()).items():
                    read.setdefault(found, (key, line))
                if is_kin and (line := self._handed_to_product(module, part)):
                    read.setdefault(ANY_NAME, (key, line))
        return read

    def _handed_to_product(self, module: str, part: ast.AST) -> int:
        """The line of the first call of product code a method gives its instance or its class, which may look any
        member of it up; 0 when it has none."""
        found = self.reach.references(module)
        receivers = {"self", *_class_names(part)}
        for call in (inner for inner in ast.walk(part) if isinstance(inner, ast.Call)):
            given = [*call.args, *(keyword.value for keyword in call.keywords)]
            if any(isinstance(value, ast.Name) and value.id in receivers for value in given):
                function = found.get(call.func)
                if isinstance(function, rename_scopes.Binding) and not rename_reach.is_judged(function.module):
                    return call.lineno
        return 0


def _header(node: ast.ClassDef) -> list[ast.AST]:
    """The parts of a class that run as it is made, its body apart."""
    return [*node.bases, *node.keywords, *node.decorator_list]


def _module_of(path: str) -> str:
    return rename_scopes.module_of_path(path) if path.endswith(".py") else ""


def _dotted(key: str) -> str:
    return key.replace(":", ".", 1)


class _Judge:
    """The compare both kinds share. listed are the listed tests' keys per side (blanked to pass), exempt the keys a
    side may lack."""

    def __init__(
        self, sides: _Sides, listed: tuple[set[str], set[str]], exempt: tuple[set[str], set[str]], kind: str
    ) -> None:
        self.sides, self.listed, self.exempt, self.kind = sides, listed, exempt, kind
        self.keyed = (sides.keyed(0), sides.keyed(1))
        self.is_change = kind == "body change"
        # a removal prints each helper that goes with a removed test, so it takes none that only a set-up reaches
        self.set_up = [sides.listed_set_up(side, listed[side]) if self.is_change else set() for side in (0, 1)]
        self.users = [_Users(sides, side, listed[side], self.set_up[side]) for side in (0, 1)]
        self.gone = self._gone_classes()
        self.refused: list[str] = []
        self.differ: list[str] = []
        self.accepted: dict[str, int] = {}  # each helper that may change -> the side it was judged at
        self.reported: set[str] = set()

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
                self.differ.append(f"{_dotted(key)} changes and {self._use(side, found)}")
                return

    def helpers(self) -> list[str]:
        """The line of each helper a body change takes with its listed tests, which a reviewer reads."""
        lines = []
        for key in sorted(self.accepted):
            old, new = self.keyed[0].get(key), self.keyed[1].get(key)
            element = (new or old)[-1]
            verb = "changed" if old and new else "added" if new else "removed"
            lines.append(f"{element.module}: {element.label} {verb}; only listed tests reach it")
        return lines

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
        if self._is_harness(element, judged):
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
        if not any(self._is_of_listed(element, side) for side in judged):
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
        elif (found := users.unnamed_use(element, ANY_IN_PRODUCT)) is None:
            return ""
        if found is None:
            return f"{element.module}: {element.label} differs"
        return f"{key} differs and {self._use(side, found)}"

    def _use(self, side: int, found: tuple[str, int]) -> str:
        user, line = found
        owner, _, member = user.rpartition(".")
        run = self.sides.unlisted_run(side, owner if member in SET_UP else user, self.listed[side])
        path = self.sides.paths[user.partition(":")[0]]
        runs = f", which {run} runs" if run else ""
        if (reader := self.users[side].followed.get(user)) and not run:
            by, at = reader
            runs = f", which {_dotted(by)} ({self.sides.paths[by.partition(':')[0]]}:{at}) may read"
        return f"is used by {_dotted(user)} ({path}:{line}){runs}; list every test it changes"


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
        leaving the module's import unread."""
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
    for entry in rmap.removed:
        own = keys[entry.id].rpartition(".")[0]
        reached = sides.reach[0].from_keys({keys[entry.id]})
        for helper in sorted(judge.accepted):
            if helper in reached or (own in judge.gone and own in (helper, helper.rpartition(".")[0])):
                printed.append(f"removed with {entry.id}: {_dotted(helper)}")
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
