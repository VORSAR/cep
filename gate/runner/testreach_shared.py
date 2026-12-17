"""The reach rule's clause 7: no function changes a value the tests of its module share, under any name, or through a
function it hands the value to (gate/runner/testreach.py)."""

import ast
from collections import defaultdict
from collections.abc import Iterator, Mapping

from gate.runner.testreach_files import (
    COMPREHENSIONS,
    FUNCTIONS,
    MUTATORS,
    File,
    Finding,
    Scope,
    bindings,
    chain_of,
    root_of,
    within,
    words,
)
from gate.runner.testreach_reads import Reach

# The same of a stream, a queue and an event: of a value the module itself made by a call.
STREAMS = frozenset({"put", "seek", "set", "truncate", "write", "writelines"})
# Calls that set an attribute of their first argument, and calls that change it.
SETTERS = words("delattr object.__delattr__ object.__setattr__ setattr type.__delattr__ type.__setattr__")
CHANGERS = words(
    "heapq.heapify heapq.heappop heapq.heappush heapq.heappushpop heapq.heapreplace next operator.delitem "
    "operator.iadd operator.ior operator.setitem random.shuffle"
)
ITEMWISE = frozenset({"enumerate", "iter", "list", "reversed", "sorted", "tuple", "zip"})  # give the items themselves
PARTS = frozenset({"get", "items", "values"})  # methods giving an object's parts, not copies of them


class Changers:
    """Which parameters each function of gate/ changes in place, itself or through another it hands them to."""

    def __init__(self, reaches: Mapping[str, Reach]) -> None:
        self.reaches = reaches
        self.known: dict[ast.AST, set[str]] = {}
        self.methods: dict[str, list[tuple[Reach, ast.AST]]] = defaultdict(list)  # those of test code, by name
        for reach in reaches.values():
            for node in reach.file.nodes if reach.file.test else ():
                if isinstance(node, FUNCTIONS) and isinstance(reach.file.parent.get(node), ast.ClassDef):
                    self.methods[node.name].append((reach, node))
        self.local: dict[tuple[str, str], list[ast.AST]] = defaultdict(list)  # (module, name) -> defs in functions
        for module, reach in reaches.items():
            for node in reach.file.nodes if reach.file.test else ():
                if isinstance(node, FUNCTIONS) and not isinstance(
                    reach.file.parent.get(node), (ast.ClassDef, ast.Module)
                ):
                    self.local[module, node.name].append(node)
                if isinstance(node, ast.Assign) and isinstance(node.value, ast.Lambda):
                    for target in node.targets:
                        self.local[module, chain_of(target)].append(node.value)

    def changed(self, reach: Reach, node: ast.AST) -> Iterator[tuple[ast.expr, bool]]:
        """(each object a node changes in place, whether it sets an attribute or an item of it)."""
        match node:
            case ast.Attribute(value=value, ctx=ast.Store() | ast.Del()):
                yield value, True
            case ast.Subscript(value=value, ctx=ast.Store() | ast.Del()):
                yield value, True
            case ast.Attribute(value=value, attr=attr) if attr in MUTATORS | STREAMS:
                yield value, False  # called here, or handed to what calls it: `addCleanup(SEEN.clear)`
            case ast.AugAssign(target=ast.Name() as target) if not _is_constant(reach.file, target):
                yield target, False
            case ast.Call(func=func, args=[first, *_]):
                names = reach.stands_for(func) or {chain_of(func)}
                if names & (SETTERS | CHANGERS):
                    yield first, bool(names & SETTERS)
        if isinstance(node, ast.Call):
            for callee, function, first in self.called(reach, node.func):
                changed = self.parameters(callee, function)
                yield from ((value, False) for name, value in _given(node, function, first) if name in changed)

    def called(self, reach: Reach, func: ast.expr) -> Iterator[tuple[Reach, ast.AST, int]]:
        """(where it is, a function the call may run, the position of its first argument)."""
        if isinstance(func, ast.Attribute) and chain_of(func.value) in ("self", "cls"):
            for callee, method in self.methods.get(func.attr, []):
                static = any(chain_of(d) == "staticmethod" for d in method.decorator_list)
                yield callee, method, 0 if static else 1
            return
        if isinstance(func, ast.Lambda):
            yield reach, func, 0
            return
        imported = reach.stands_for(func)
        if not imported:
            yield from ((reach, function, 0) for function in self.local.get((reach.file.module, chain_of(func)), []))
        for dotted in imported or {f"{reach.file.module}.{chain_of(func)}"}:
            file, rest = reach.tree.module_of(dotted)
            function = file.defs.get(rest[0]) if file is not None and len(rest) == 1 else None
            if isinstance(function, FUNCTIONS):
                yield self.reaches[file.module], function, 0

    def parameters(self, reach: Reach, function: ast.AST) -> set[str]:
        """The names of the parameters a function changes."""
        if function in self.known:
            return self.known[function]
        self.known[function] = set()  # a recursive call adds nothing of its own
        named = {a.arg for a in ast.walk(function.args) if isinstance(a, ast.arg)}
        changed: set[str] = set()
        for node in ast.walk(function):
            for value, _ in self.changed(reach, node):
                changed |= {root.id for one in _alternatives(value) if (root := root_of(one)) is not None} & named
        self.known[function] = changed
        return changed


def _given(call: ast.Call, function: ast.AST, first: int) -> Iterator[tuple[str, ast.expr]]:
    """(the parameter, the value a call gives it), the call's first value going to the parameter at `first`."""
    a = function.args
    positional = [p.arg for p in (*a.posonlyargs, *a.args)][first:]
    for k, value in enumerate(call.args):
        if k < len(positional):
            yield positional[k], value
        elif a.vararg is not None:
            yield a.vararg.arg, value
    named = {p.arg for p in (*a.posonlyargs, *a.args, *a.kwonlyargs)}
    for keyword in call.keywords:
        if keyword.arg in named:
            yield keyword.arg, keyword.value
        elif a.kwarg is not None:
            yield a.kwarg.arg, keyword.value


def _is_receiver(file: File, function: ast.AST, name: str) -> bool:
    """A name is a method's instance or its class: the method's first parameter, which nothing in it binds again. A
    local of the same name holds whatever it was given."""
    if not isinstance(function, FUNCTIONS) or not isinstance(file.parent.get(function), ast.ClassDef):
        return False
    if any(chain_of(d) == "staticmethod" for d in function.decorator_list) or _binds_itself(function, name):
        return False
    return [a.arg for a in (*function.args.posonlyargs, *function.args.args)][:1] == [name]


def _binds_itself(function: ast.AST, name: str) -> bool:
    """Whether anything in a function's body binds a name, a parameter apart: in a scope inside it too."""
    return any(
        name in (getattr(node, "name", None), getattr(node, "asname", None), getattr(node, "rest", None))
        or (isinstance(node, ast.Name) and node.id == name and not isinstance(node.ctx, ast.Load))
        for statement in (function.body if isinstance(function, FUNCTIONS) else [function.body])
        for node in ast.walk(statement)
    )


def _is_constant(file: File, node: ast.expr) -> bool:
    """A name `+=` gives a new value, since every value it is given, in any scope of the file, is one that does not
    change: a number, text, a tuple, a comparison, or one made of these."""
    stack, seen = [node], set()
    while stack:
        match stack.pop():
            case ast.Name(id=name):
                stack += file.assigned.get(name, []) if name not in seen else []
                seen.add(name)
            case ast.BinOp(left=left, right=right):
                stack += [left, right]
            case ast.Constant() | ast.JoinedStr() | ast.Tuple() | ast.Compare():
                pass
            case _:
                return False
    return True


def _given_out(reach: Reach, function: ast.AST, _: int) -> str | None:
    """The module's value a function returns itself; its own name when it is cached, so every call gets one value."""
    if isinstance(function, ast.Lambda):
        return None
    cached = any(chain_of(d.func if isinstance(d, ast.Call) else d).endswith("cache") for d in function.decorator_list)
    if cached:
        return f"{function.name}()"
    scope = Scope(reach.file, function)
    for node in ast.walk(function):
        if isinstance(node, ast.Return) and node.value is not None:
            for one in _alternatives(node.value):
                root = root_of(one)
                if root is not None and root.id in reach.file.values and not scope.binds(root.id):
                    return root.id
    return None


def _alternatives(node: ast.expr) -> Iterator[ast.expr]:
    """The expressions whose value an expression may be: `a or b`, `a if x else b`, `(n := a)`."""
    match node:
        case ast.BoolOp(values=values):
            yield from (one for value in values for one in _alternatives(value))
        case ast.IfExp(body=body, orelse=orelse):
            yield from (*_alternatives(body), *_alternatives(orelse))
        case ast.NamedExpr(value=value):
            yield from _alternatives(value)
        case _:
            yield node


class Shared:
    """Clause 7 over one test module: what its functions change that its tests share."""

    def __init__(self, reach: Reach, changers: Changers) -> None:
        self.reach, self.file, self.changers = reach, reach.file, changers
        self.setter = False  # whether the change _owner looks at sets an attribute or an item
        self.kept = self._kept()

    def shared(self) -> Iterator[Finding]:
        for node in self.file.nodes:
            if isinstance(node, ast.Global):
                yield from (self._shared(node, name) for name in node.names)
                continue
            for changed, setter in self._changed(node):
                if (owner := self._owner(changed, setter)) is not None:
                    yield self._shared(node, owner)

    def _shared(self, node: ast.AST, name: str) -> Finding:
        text = f"{name} is shared by the module's tests; each test owns its world (testing.md rule 3)"
        return self.reach.finding(node, "7", text)

    def _changed(self, node: ast.AST) -> Iterator[tuple[ast.expr, bool]]:
        """(each shared object a node may change in place, itself or through a function it calls, whether it sets an
        attribute or an item of it)."""
        stream = isinstance(node, ast.Attribute) and node.attr in STREAMS
        for value, setter in self.changers.changed(self.reach, node):
            for one in _alternatives(value):
                root = root_of(one)
                made = self.file.values.get(root.id, ()) if root is not None else ()
                if stream and not any(isinstance(value, ast.Call) for value in made):
                    continue
                if setter or self._holds_values(one):
                    yield one, setter

    def _holds_values(self, node: ast.expr) -> bool:
        """A value of test code, or the process's environment: a product module's own state is not this clause's."""
        if self._own_class(node):
            return True
        root = root_of(node)
        if root is None:
            return self._result(node) is not None
        if root.id not in self.file.names:
            return not (isinstance(node, ast.Name) and node.id in self.file.defs)
        for dotted in self.reach.stands_for(node):
            module = within(dotted, self.reach.tree.tests)
            if (module and dotted != module) or within(dotted, ("os.environ",)):
                return True
        return False

    def _owner(self, node: ast.expr, setter: bool = False) -> str | None:
        """The shared name an object is reached from, when the code is in a function and no scope of it binds the
        name; None for an object of the function's own. An attribute or an item set on an object is a change whatever
        the object is, under another name too. Each name on the way is followed once: what it was given has been
        looked at whole, whoever asks again."""
        self.seen: set[tuple[ast.AST, str]] = set()
        self.setter = setter
        return self._reached_from(node)

    def _reached_from(self, node: ast.expr) -> str | None:
        if own := self._own_class(node, any_class=self.setter):
            return own
        root = root_of(node)
        if root is None:
            return self._result(node)
        scope, inside, own = self.file.parent.get(root), False, False
        while scope is not None:
            if isinstance(scope, COMPREHENSIONS):
                names = {n.id for g in scope.generators for n in ast.walk(g.target) if isinstance(n, ast.Name)}
                own = own or root.id in names
            if isinstance(scope, (*FUNCTIONS, ast.Lambda)):
                inside = True
                if own or root.id in self._locals(scope):
                    return self._alias(scope, node, root)
            scope = self.file.parent.get(scope)
        if not inside or not (root.id in self.file.top or root.id in self.file.names):
            return None
        if root.id in self.reach.modules and isinstance(node, ast.Name):
            return None  # a store on the module itself is clause 2's
        return root.id if root.id not in self.reach.modules else ".".join(chain_of(node).split(".")[:2]) or root.id

    def _own_class(self, node: ast.expr, any_class: bool = False) -> str:
        """The class of an instance, when an object is reached through it: `type(self)`, `self.__class__` or
        `__class__`, by the class's name when the instance is the method's own. Every test shares it, unless a function
        makes the class; "" then, and for any other object. With any_class the class of any other instance is given
        too, as the source names it: what it is, is not known."""
        while True:
            match node:
                case ast.Attribute(value=instance, attr="__class__"):
                    break
                case ast.Call(func=ast.Name(id="type"), args=[instance]):
                    break
                case ast.Name(id="__class__") as instance:
                    break
                case ast.Attribute(value=value) | ast.Subscript(value=value):
                    node = value
                case _:
                    return ""
        around, scope = [], self.file.parent.get(node)
        while scope is not None:
            around.append(scope)
            scope = self.file.parent.get(scope)
        place = next((k for k, s in enumerate(around) if isinstance(s, ast.ClassDef)), None)
        method = around[place - 1] if place else None
        first = (
            [a.arg for a in (*method.args.posonlyargs, *method.args.args)][:1] if isinstance(method, FUNCTIONS) else []
        )
        if not place or chain_of(instance) not in ("self", "cls", "__class__", *first):
            return ast.unparse(node) if any_class else ""
        return "" if any(isinstance(s, FUNCTIONS) for s in around[place + 1 :]) else around[place].name

    def _result(self, node: ast.expr) -> str | None:
        """The shared value the function called gives out: its module's own, or one value for every call."""
        while isinstance(node, (ast.Attribute, ast.Subscript)):
            node = node.value
        if not isinstance(node, ast.Call):
            return None
        return next(
            (name for called in self.changers.called(self.reach, node.func) if (name := _given_out(*called))), None
        )

    def _alias(self, scope: ast.AST, node: ast.expr, root: ast.Name) -> str | None:
        """The shared value a local name, or an attribute of a method's `self` or `cls`, was given: changed through
        either, it is changed for every test. A `self` or a `cls` the function binds itself stands for the class when
        an attribute is set on it and what it was given is not known."""
        if root.id in ("self", "cls") and _is_receiver(self.file, scope, root.id):
            parts = chain_of(node).split(".")
            return self.kept.get(parts[1]) if len(parts) > 1 else None
        if (scope, root.id) in self.seen:
            return None
        self.seen.add((scope, root.id))
        for value in self._given_values(scope, root.id):
            for one in _alternatives(value):
                if isinstance(one, ast.Call) and isinstance(one.func, ast.Attribute) and one.func.attr in PARTS:
                    one = one.func.value
                if (self.setter or self._holds_values(one)) and (owner := self._reached_from(one)) is not None:
                    return owner
        return root.id if self.setter and root.id in ("self", "cls") and _binds_itself(scope, root.id) else None

    def _given_values(self, scope: ast.AST, name: str) -> Iterator[ast.expr]:
        """What a function gives one of its names: a default, and each value assigned; for an item of a loop over
        `zip(a, b)` and its like, the collections themselves, and for one over `(a, b)`, or of a tuple, its items."""
        a = scope.args
        positional = [p.arg for p in (*a.posonlyargs, *a.args)]
        defaults = zip(reversed(positional), reversed(a.defaults), strict=False)
        yield from (value for parameter, value in defaults if parameter == name)
        keywords = zip(a.kwonlyargs, a.kw_defaults, strict=True)
        yield from (value for parameter, value in keywords if parameter.arg == name and value is not None)
        for value, iterated in Scope(self.file, scope).assigned.get(name, []) if isinstance(scope, FUNCTIONS) else []:
            if iterated and isinstance(value, ast.Call) and chain_of(value.func) in ITEMWISE:
                yield from value.args
            elif isinstance(value, ast.Tuple) or (iterated and isinstance(value, (ast.List, ast.Set))):
                yield from value.elts
            else:
                yield value

    def _kept(self) -> dict[str, str]:
        """An attribute of a class or its instances -> the shared value it was given: `self.rows = ROWS`."""
        self.kept = {}
        kept = {}
        for node in self.file.nodes:
            if not isinstance(node, ast.Assign) or (root_of(node.value) is None and not self._own_class(node.value)):
                continue
            if self._holds_values(node.value):
                for target in node.targets:
                    chain = chain_of(target).split(".")
                    if len(chain) == 2 and chain[0] in ("self", "cls") and (owner := self._owner(node.value)):
                        kept[chain[1]] = owner
                    if len(chain) == 1 and isinstance(self.file.parent[node], ast.ClassDef):
                        kept[chain[0]] = chain_of(root_of(node.value)) or self._own_class(node.value)
        return kept

    def _locals(self, function: ast.AST) -> set[str]:
        """The names a function binds, an import apart: it binds what every module shares."""
        names = {a.arg for a in ast.walk(function.args) if isinstance(a, ast.arg)}
        for s in function.body if isinstance(function, FUNCTIONS) else [function.body]:
            names |= {name for name, node in bindings(s) if not isinstance(node, ast.alias)}
        return names
