"""Where a test's own object goes: from a method of its class to the helpers, the fixtures and the names that are given
it, by itself or inside another value, and to product code, which may look any name of it up."""

import ast
import collections
import dataclasses
import unittest
from collections.abc import Collection, Iterable

from gate.bench import rename_looks, rename_reach, rename_scopes

HANDS = "gives a test to product code, which may look any name up"
CONTAINERS = (dict, list, set, tuple, collections.deque)
# A container's methods: what one gives may be what the container holds.
CONTAINER_METHODS = frozenset(name for cls in CONTAINERS for name in dir(cls) if not name.startswith("_"))
# The builtins that give nothing of the object they are given: a text, a number, or one attribute.
GIVES_NOTHING = frozenset(
    {"bool", "delattr", "format", "getattr", "hasattr", "id", "isinstance", "issubclass", "len", "print", "repr"}
    | {"setattr", "str", "type"}
)
OWN = frozenset(dir(unittest.TestCase))  # unittest's methods, outside the repository on any object
READS = (ast.Name, ast.Attribute)
Target = ast.expr | str  # what takes a value: an expression, or a parameter's or a pattern's name


@dataclasses.dataclass(frozen=True)
class _Body:
    """What one part of the source passes on: each target with the value it takes, whole or an item of it, its calls,
    what it gives back, the functions inside it, itself the first, and what it names."""

    pairs: list[tuple[Target, ast.expr]]
    calls: list[ast.Call]
    given_back: list[ast.expr]
    functions: list[rename_looks.Function]
    values: list[ast.expr]  # each name, attribute and lambda it uses without calling it or reading an attribute of it
    methods: list[rename_looks.Function]  # the methods of the classes inside it
    operands: list[ast.expr]  # what an operator, a comparison or a subscript is given


def _body(node: ast.AST) -> _Body:
    body = _Body([], [], [], [], [], [], [])
    used = {id(n.func) for n in ast.walk(node) if isinstance(n, ast.Call)}
    used |= {id(n.value) for n in ast.walk(node) if isinstance(n, ast.Attribute)}
    for inner in ast.walk(node):
        is_read = isinstance(getattr(inner, "ctx", ast.Load()), ast.Load) and id(inner) not in used
        if is_read and isinstance(inner, (*READS, ast.Lambda)):
            body.values.append(inner)
    for inner in ast.walk(node):
        match inner:
            case ast.Assign(targets=targets, value=value):
                for target in targets:
                    pairs = [(part, item or value) for part, item in rename_looks.given(target, value)]
                    body.pairs.extend(pairs)
                    body.operands.extend(item for part, item in pairs if isinstance(part, ast.Subscript))
            case ast.AnnAssign(target=target, value=value) if value is not None:
                body.pairs.append((target, value))
            case ast.NamedExpr(target=target, value=value) | ast.AugAssign(target=target, value=value):
                body.pairs.append((target, value))
            case ast.For(target=target, iter=value) | ast.AsyncFor(target=target, iter=value):
                body.pairs.append((target, value))
            case ast.comprehension(target=target, iter=value):
                body.pairs.append((target, value))
            case ast.withitem(optional_vars=ast.expr() as target, context_expr=value):
                body.pairs.append((target, value))
            case ast.Match(subject=value, cases=cases):
                captures = (n for case in cases for n in ast.walk(case.pattern))
                names = (getattr(n, "name", None) or getattr(n, "rest", None) for n in captures)
                body.pairs.extend((name, value) for name in names if isinstance(name, str))
            case ast.Return(value=ast.expr() as value) | ast.Yield(value=ast.expr() as value):
                body.given_back.append(value)
            case ast.YieldFrom(value=value):
                body.given_back.append(value)
            case ast.Call():
                body.calls.append(inner)
            case ast.ClassDef(body=members):
                body.methods.extend(m for m in members if isinstance(m, rename_looks.FUNCTIONS))
            case ast.BinOp(left=left, right=right):
                body.operands.extend((left, right))
            case ast.Compare(left=left, comparators=others):
                body.operands.extend((left, *others))
            case ast.Subscript(slice=place):
                body.operands.append(place)
        if isinstance(inner, (*rename_looks.FUNCTIONS, ast.Lambda)):
            body.functions.append(inner)
            arguments = inner.args
            named = [*arguments.posonlyargs, *arguments.args]
            pairs = [
                *zip(reversed(named), reversed(arguments.defaults), strict=False),
                *zip(arguments.kwonlyargs, arguments.kw_defaults, strict=True),
            ]
            body.pairs.extend((argument.arg, value) for argument, value in pairs if value is not None)
    return body


class Spread:
    """The names that may hold an object of some test classes, or one of the classes, in each part of what runs on them:
    parts are the bodies that run, each with its object's key, and tests the classes' keys. A name is followed by its
    spelling through a whole body, the functions inside it too, and an attribute by its spelling everywhere."""

    def __init__(self, looks: rename_looks.Looks, parts: Iterable[tuple[str, ast.AST]], tests: Collection[str]) -> None:
        self.looks, self.parts = looks, list(parts)
        self.bodies = [looks.cached(node, _body) for _, node in self.parts]
        self.names: list[set[str]] = [set() for _ in self.parts]
        self.attributes: set[str] = set()
        self.given_back: set[int] = set()  # the parts, by place, whose calls give a test back
        self.handed: set[tuple[str, int]] = set()  # the key and the line of what gives a test to product code
        self.place = {id(f): k for k, body in enumerate(self.bodies) for f in body.functions}
        self.methods: dict[str, list[rename_looks.Function]] = {}
        for key, node in self.parts:
            own = [node] if isinstance(node, rename_looks.FUNCTIONS) and "." in key.partition(":")[2] else []
            for method in (*own, *looks.cached(node, _body).methods):
                self.methods.setdefault(method.name, []).append(method)
        # what Python runs for an operator, an item or a call of an object, without its name
        self.special = [f for name, methods in self.methods.items() if name[:2] == "__" == name[-2:] for f in methods]
        self._changed = True
        self.loose: list[rename_looks.Function] = []  # each function a part names and does not call: anyone may
        self.has_loose_product = False
        for (key, _), body in zip(self.parts, self.bodies, strict=True):
            self._find_loose(key.partition(":")[0], body)
        for cls in sorted(tests):
            self._start(cls)
        while self._changed:
            self._changed = False
            for k in range(len(self.parts)):
                self._pass_on(k)

    def _find_loose(self, module: str, body: _Body) -> None:
        for value in body.values:
            self.loose += self.looks.functions(module, value)
            self.has_loose_product |= self.looks.is_product_function(module, value)

    def _start(self, cls: str) -> None:
        """Each function that is given an instance of a test class, or the class, when it is called on one."""
        module, parts = cls.partition(":")[0], {id(node): key for key, node in self.parts}
        for node in (n for n in self.looks.nodes(cls) if isinstance(n, ast.ClassDef)):
            for method in (m for m in node.body if isinstance(m, rename_looks.FUNCTIONS)):
                if not rename_scopes.is_static(node, method):
                    self._take(method, rename_looks.first_parameter(method))
            for statement, value in self.looks.bound_values(node):
                for function in self.looks.functions(module, value):
                    self._take(function, rename_looks.first_parameter(function))
                if id(statement) in parts and self.looks.is_product_function(module, value):
                    self.handed.add((parts[id(statement)], statement.lineno))

    def held(self, k: int) -> set[str]:
        """The names of the k-th part that may hold a test."""
        return self.names[k]

    def _take(self, function: rename_looks.Function, name: str) -> None:
        k = self.place.get(id(function))
        if k is not None and name and name not in self.names[k]:
            self.names[k].add(name)
            self._changed = True

    def _bind(self, k: int, target: Target) -> None:
        match target:
            case str() | ast.Name():
                name = target if isinstance(target, str) else target.id
                key, node = self.parts[k]
                is_member = "." in key.partition(":")[2] and isinstance(node, (ast.Assign, ast.AnnAssign))
                names = self.attributes if is_member else self.names[k]
                self._changed |= name not in names
                names.add(name)
            case ast.Attribute(attr=name):
                self._name_attribute(name)
            case ast.Subscript(value=part) | ast.Starred(value=part):
                self._bind(k, part)
            case ast.Tuple(elts=parts) | ast.List(elts=parts):
                for part in parts:
                    self._bind(k, part)

    def _name_attribute(self, name: str) -> None:
        self._changed |= name not in self.attributes
        self.attributes.add(name)

    def _pass_on(self, k: int) -> None:
        body = self.bodies[k]
        for target, value in body.pairs:
            if self._holds(k, value):
                self._bind(k, target)
        for call in body.calls:
            self._call(k, call)
        if any(self._holds(k, value) for value in body.operands):
            self._give(self.special)
        if k not in self.given_back and any(self._holds(k, value) for value in body.given_back):
            self.given_back.add(k)
            self._changed = True

    def _holds(self, k: int, value: ast.expr | None) -> bool:
        """Whether a value may be a test, or hold one for who takes it apart."""
        match value:
            case ast.Name(id=name):
                return name in self.names[k]
            case ast.Attribute(attr=name):
                # a property of that name may give it back, and a __getattr__ under any
                getters = [*self.methods.get(name, []), *self.methods.get("__getattr__", [])]
                return name in self.attributes or any(map(self._gives_back, getters))
            case ast.Tuple(elts=parts) | ast.List(elts=parts) | ast.Set(elts=parts) | ast.BoolOp(values=parts):
                return any(self._holds(k, part) for part in parts)
            case ast.Dict(keys=keys, values=values):
                return any(self._holds(k, part) for part in (*keys, *values))
            case ast.IfExp(body=first, orelse=second) | ast.BinOp(left=first, right=second):
                return self._holds(k, first) or self._holds(k, second)
            case (
                ast.Starred(value=part) | ast.NamedExpr(value=part) | ast.Subscript(value=part) | ast.Await(value=part)
            ):
                return self._holds(k, part)
            case ast.Lambda(body=part) | ast.ListComp(elt=part) | ast.SetComp(elt=part) | ast.GeneratorExp(elt=part):
                return self._holds(k, part)
            case ast.DictComp(key=first, value=second):
                return self._holds(k, first) or self._holds(k, second)
            case ast.Call():
                return self._gives(k, value)
        return False

    def _gives_back(self, function: rename_looks.Function) -> bool:
        return self.place.get(id(function)) in self.given_back

    def _gives(self, k: int, call: ast.Call) -> bool:
        """Whether a call may give a test: a helper that gives one back, a container that holds one, or code outside the
        repository that is given one. A fixture made with a test is none, as its names are its own class's, unless a
        special method of it gives the test back, as a container's does."""
        func = call.func
        if isinstance(func, ast.Name) and func.id == "super":
            return True
        called = self._called(k, func)
        methods = (f for cls in called.cls for f in self._methods_of(cls))
        if any(f.name[:2] == "__" == f.name[-2:] and self._gives_back(f) for f in methods):
            return True
        for function, _ in called.functions:
            if self._holds(k, function.body) if isinstance(function, ast.Lambda) else self._gives_back(function):
                return True
        if not called.functions and getattr(func, "attr", "") in CONTAINER_METHODS and self._holds(k, func.value):
            return True
        gives_nothing = isinstance(func, ast.Name) and func.id in GIVES_NOTHING
        may_give = called.is_open or (called.is_outside and not gives_nothing)
        is_given = any(self._holds(k, value) for value in _arguments(call))
        return (may_give and is_given) or (called.is_open and self._holds(k, func))

    def _called(self, k: int, func: ast.expr, seen: frozenset[str] = frozenset()) -> _Called:
        """What a call's function may be."""
        key, node = self.parts[k]
        module = key.partition(":")[0]
        looks = self.looks
        if isinstance(func, ast.Lambda):
            return _Called([(func, 0)])
        reference = looks.references(module).get(func)
        is_local = isinstance(func, ast.Name) and isinstance(reference, rename_scopes.Binding) and bool(reference.scope)
        if is_local and not looks.hierarchy.is_class(reference):
            defs = [f for f in self.bodies[k].functions if getattr(f, "name", "") == func.id]
            called = _Called([(f, 0) for f in defs])
            values = looks.local_values(node).get(func.id, []) if func.id not in seen else []
            for value in values:
                if isinstance(value, (*READS, ast.Lambda)):
                    called.add(self._called(k, value, seen | {func.id}))
                called.is_open |= isinstance(value, ast.expr) and not isinstance(value, (*READS, ast.Lambda))
            # a parameter, a loop's item: one value more than the defs of that name
            called.is_open |= values.count(None) > len(defs) or not called.is_known()
            return called
        called = _Called([])
        for one in looks.hierarchy.denoted(module, func, reference) if reference is not None else []:
            if isinstance(one, rename_scopes.Binding) and not rename_reach.is_judged(one.module):
                called.is_product = True
            elif isinstance(one, rename_scopes.Binding) and looks.hierarchy.is_class(one):
                called.cls.append(one)
            elif isinstance(one, rename_scopes.Binding):
                called.functions += [(f, self._skipped(module, func, one, f)) for f in looks.object_functions(one)]
        if not called.is_known() and isinstance(func, ast.Attribute):
            # a method of an object, or a class, that is not followed: each of that name may be it
            called.functions = [(f, skipped) for f in self.methods.get(func.attr, []) for skipped in (1, 0)]
            called.is_product = func.attr in looks.product_methods()
        if not called.is_known():
            kind = getattr(reference, "kind", "") if isinstance(func, (ast.Name, ast.Attribute)) else "open"
            is_outside = reference is None or kind in rename_scopes.OUTSIDE_KINDS or getattr(func, "attr", "") in OWN
            called.is_outside = kind != "open" and is_outside
            called.is_open = not called.is_outside
        return called

    def _skipped(self, module: str, func: ast.expr, one: rename_scopes.Binding, function: rename_looks.Function) -> int:
        """How many of a function's parameters the call's arguments do not fill: the instance, or the class, that a
        method is called on."""
        owner = rename_scopes.Binding(one.module, one.scope[:-1], one.scope[-1]) if one.scope else None
        node = self.looks.hierarchy.node(owner) if owner is not None else None
        if node is None or not isinstance(func, ast.Attribute) or isinstance(function, ast.Lambda):
            return 0
        if rename_scopes.is_static(node, function):
            return 0
        on = self.looks.references(module).get(func.value)
        is_on_class = isinstance(on, rename_scopes.Binding) and self.looks.hierarchy.is_class(on)
        is_class_method = function in self.looks.class_methods(f"{one.module}:{'.'.join(one.scope)}")
        return 0 if is_on_class and not is_class_method else 1

    def _call(self, k: int, call: ast.Call) -> None:
        key, module, func = self.parts[k][0], self.parts[k][0].partition(":")[0], call.func
        is_given = any(self._holds(k, value) for value in _arguments(call))
        is_on_test = isinstance(func, ast.Attribute) and self._holds(k, func.value)
        called = self._called(k, func) if is_given or is_on_test else _Called([])
        for function, skipped in called.functions if is_on_test else []:
            if skipped:
                self._take(function, rename_looks.first_parameter(function))
        if not is_given:
            return
        is_product = called.is_product or (called.is_open and self.has_loose_product)
        for function, skipped in called.functions:
            self._fill(k, call, function, skipped)
        for cls in called.cls:
            self._make(k, call, cls)
        given: list[rename_looks.Function] = [*self.loose, *self.special] if called.is_open else []
        if called.is_outside:
            # unittest, a partial or a map calls the function it is given beside the test with it
            for value in _arguments(call):
                named = self.looks.references(module).get(value)
                is_module = isinstance(named, rename_scopes.RepoModule) and not rename_reach.is_judged(named.module)
                is_product |= is_module or self.looks.is_product_function(module, value)
                given += self.looks.functions(module, value)
            # setattr(world, "case", self), SimpleNamespace(case=self): the name is the attribute's that takes the test
            last = max((n for n, value in enumerate(call.args) if self._holds(k, value)), default=0)
            spelled = [value.value for value in call.args[:last] if isinstance(value, ast.Constant)]
            for name in (*spelled, *(keyword.arg for keyword in call.keywords if self._holds(k, keyword.value))):
                if isinstance(name, str):
                    self._name_attribute(name)
        self._give(given)
        if isinstance(func, ast.Attribute) and func.attr in CONTAINER_METHODS and not called.functions:
            self._bind(k, func.value)
        if is_product:
            self.handed.add((key, call.lineno))

    def _give(self, functions: Iterable[rename_looks.Function]) -> None:
        for function in functions:
            for name in _parameters(function):
                self._take(function, name)

    def _methods_of(self, cls: rename_scopes.Binding) -> list[ast.FunctionDef | ast.AsyncFunctionDef]:
        nodes = [self.looks.hierarchy.node(owner) for owner in self.looks.hierarchy.mro(cls)]
        return [m for n in nodes if n is not None for m in n.body if isinstance(m, rename_looks.FUNCTIONS)]

    def _fill(self, k: int, call: ast.Call, function: rename_looks.Function, skipped: int) -> None:
        """The parameters of a function that a call gives a test, by place or by name."""
        arguments = function.args
        places = [a.arg for a in (*arguments.posonlyargs, *arguments.args)][skipped:]
        rest = [a.arg for a in (arguments.vararg, arguments.kwarg) if a is not None]
        for place, value in enumerate(call.args):
            if self._holds(k, value):
                taken = places[place:] + rest if isinstance(value, ast.Starred) else (places[place : place + 1] or rest)
                for name in taken:
                    self._take(function, name)
        for keyword in (w for w in call.keywords if self._holds(k, w.value)):
            for name in [keyword.arg] if keyword.arg in _parameters(function) else _parameters(function):
                self._take(function, name)

    def _make(self, k: int, call: ast.Call, cls: rename_scopes.Binding) -> None:
        """A fixture made with a test: its __init__ takes it, or each field the class declares."""
        made = [f for f in self._methods_of(cls) if f.name == "__init__"]
        for function in made:
            self._fill(k, call, function, 1)
        for owner in self.looks.hierarchy.mro(cls) if not made else ():
            node = self.looks.hierarchy.node(owner)
            for field in (s.target for s in (node.body if node is not None else []) if isinstance(s, ast.AnnAssign)):
                if isinstance(field, ast.Name):
                    self._name_attribute(field.id)


@dataclasses.dataclass
class _Called:
    """What a call may run: functions, each with how many parameters come before the arguments, the fixture classes it
    makes an instance of, product code, code outside the repository, or (is_open) any function that is handed about."""

    functions: list[tuple[rename_looks.Function, int]]
    cls: list[rename_scopes.Binding] = dataclasses.field(default_factory=list)
    is_product: bool = False
    is_outside: bool = False
    is_open: bool = False

    def is_known(self) -> bool:
        return bool(self.functions or self.cls or self.is_product or self.is_outside or self.is_open)

    def add(self, other: _Called) -> None:
        self.functions += other.functions
        self.cls += other.cls
        self.is_product |= other.is_product
        self.is_outside |= other.is_outside
        self.is_open |= other.is_open


def _arguments(call: ast.Call) -> list[ast.expr]:
    return [*call.args, *(keyword.value for keyword in call.keywords)]


def _parameters(function: rename_looks.Function) -> list[str]:
    return [argument.arg for argument in ast.walk(function.args) if isinstance(argument, ast.arg)]
