"""The reach rule's clause 7: no function changes a value the tests of its module share, under any name, or through a
function it hands the value to (gate/runner/testreach.py).

`Values.sources` is the one walk: from an object a function changes back to every value it may be, or be a part of. A
step into a value is an attribute's name, or ITEM for an item; what makes a new collection of the same items (`list`,
`.copy()`) ends the walk for the collection and not for an item of it."""

import ast
import contextlib
import dataclasses
from collections import defaultdict
from collections.abc import Iterator, Mapping, Sequence

from gate.runner.testreach_files import (
    COMPREHENSIONS,
    FUNCTIONS,
    MUTATORS,
    File,
    Finding,
    Tree,
    bindings,
    chain_of,
    constant_text,
    is_dunder,
    put_in,
    within,
    words,
)
from gate.runner.testreach_reads import Reach

# The same of a stream, a queue and an event: of a value the module itself made by a call.
STREAMS = frozenset({"put", "seek", "set", "truncate", "write", "writelines"})
# Calls that set an attribute of their first argument, and calls that change it.
SETTERS = words("delattr object.__delattr__ object.__setattr__ setattr type.__delattr__ type.__setattr__")
CHANGERS = words(
    "bisect.insort bisect.insort_left bisect.insort_right heapq.heapify heapq.heappop heapq.heappush "
    "heapq.heappushpop heapq.heapreplace next operator.delitem operator.iadd operator.ior operator.setitem "
    "random.shuffle"
) | {f"{kind}.{method}" for kind in ("bytearray", "dict", "list", "set") for method in MUTATORS}
# Calls and methods that make a new collection of the items they are given, and those that give an item itself.
COLLECTIONS = words(
    "collections.ChainMap collections.OrderedDict collections.deque copy.copy dict enumerate filter frozenset iter "
    "itertools.chain itertools.islice itertools.pairwise itertools.product itertools.zip_longest list reversed set "
    "sorted tuple zip"
)
PAIRS = words("enumerate itertools.pairwise itertools.product itertools.zip_longest zip")
COLLECTED = words("__iter__ copy difference intersection items keys symmetric_difference union values")
ITEMS = words("functools.reduce max min next random.choice")
# Calls and methods whose result is used up as it is read, and those that start from a patch.
ITERATORS = words("ast.iter_child_nodes ast.walk csv.reader enumerate filter iter map re.finditer reversed zip")
ITERATED = words("finditer glob iterdir rglob")
PATCH = "unittest.mock.patch"
# A call that changes the whole process -> what puts it back: the same function, unless another does.
PROCESS = {
    "atexit.register": "atexit.unregister",
    "gc.disable": "gc.enable",
    "locale.setlocale": "locale.setlocale",
    "logging.disable": "logging.disable",
    "os.chdir": "os.chdir",
    "os.fchdir": "os.fchdir",
    "os.umask": "os.umask",
    "random.seed": "random.setstate",
    "resource.setrlimit": "resource.setrlimit",
    "signal.set_wakeup_fd": "signal.set_wakeup_fd",
    "signal.signal": "signal.signal",
    "socket.setdefaulttimeout": "socket.setdefaulttimeout",
    "sys.setrecursionlimit": "sys.setrecursionlimit",
    "sys.setswitchinterval": "sys.setswitchinterval",
    "unittest.installHandler": "unittest.removeHandler",
    "warnings.filterwarnings": "warnings.catch_warnings",
    "warnings.simplefilter": "warnings.catch_warnings",
}
CLEANUPS = words("addAsyncCleanup addClassCleanup addCleanup callback")
TAKEN = words("__getitem__ get pop popitem popleft setdefault")
TEXTS = words(  # methods, and functions of os.path, that give text
    "abspath basename decode dirname format join lower lstrip normpath realpath removeprefix removesuffix replace "
    "rstrip strftime strip upper"
)
ITEM = ""
PUT = ("<",)  # in place of a way: the value is itself an item of the object, as an argument is of `*rows`
INSIDE = (">",)  # at the end of a way through a collection: the item it leads to, or one inside that
DEEPEST = 4  # steps kept of a way into a value; those beyond say nothing more
WALK = 120  # calls of the walk one inside another at most: deeper, Python's own limit would end it
TOO_FAR = (
    f"the rule follows a changed value through {WALK} values at most, and this one lies further; it refuses what it "
    "cannot follow: make the chain shorter"
)
CLASS_SET_UP = frozenset({"setUpClass", "tearDownClass"})  # run once, for the class: what they set is their work
INSTANCE_SET_UP = frozenset({"__init__", "__post_init__", "asyncSetUp", "setUp"})  # run before each test, or first
SET_UPS = INSTANCE_SET_UP | CLASS_SET_UP | {"asyncTearDown", "tearDown"}

type Way = tuple[str, ...]


@dataclasses.dataclass(frozen=True)
class Given:
    """A source of a value that is a function's parameter: what it is, each call of the function decides."""

    function: ast.AST
    name: str
    way: Way


@dataclasses.dataclass(frozen=True)
class Change:
    """An object changed in place: the expression, the way from its value to the object, and whether an attribute or an
    item is set on it, which is a change whatever the object is."""

    node: ast.expr
    way: Way
    sets: bool


@dataclasses.dataclass(frozen=True)
class Attribute:
    """A value a class, or a method of it, gives an attribute."""

    reach: Reach
    cls: ast.ClassDef
    value: ast.expr
    way: Way
    of_class: bool  # on the class itself, so every instance has the one value


class Constants:
    """Which values never change, over every file: those no function can change for another."""

    def __init__(self, tree: Tree) -> None:
        self.tree = tree

    def holds(self, file: File, values: Sequence[ast.expr | None], way: Way = ()) -> bool:
        """Whether what `way` leads to from each of the values is a number, text, a comparison, or a tuple: of these
        alone when it is an item of something, since a way may stop short of the item a loop unpacks."""
        stack = [(file, value, way) for value in values]
        seen = set()
        while stack:
            here, node, way = stack.pop()
            if self.is_text(here, node):
                continue
            match node:
                case ast.Name() | ast.Attribute():
                    found = [(f, f.values.get(name)) for f, name in self._named(here, node)]
                    if not found or any(not given for _, given in found):
                        return False
                    stack += [(f, value, way) for f, given in found if (f, node) not in seen for value in given]
                    seen |= {(f, node) for f, _ in found}
                case ast.BinOp(left=left, right=right):
                    stack += [(here, left, way), (here, right, way)]
                case ast.Tuple(elts=items):
                    stack += [(here, item, _past(way)) for item in items] if way else []
                case ast.List(elts=items) | ast.Set(elts=items) | ast.Dict(values=items) if items and way not in (
                    (),
                    INSIDE,
                ):
                    stack += [(here, item, _past(way)) for item in items]
                case ast.Constant() | ast.Compare() | ast.UnaryOp() | ast.Lambda():
                    pass
                case ast.Call(func=ast.Name(id="tuple" | "frozenset"), args=items) if len(items) < 2:
                    stack += [(here, item, way) for item in items] if way and way != INSIDE else []
                case ast.GeneratorExp(elt=item) | ast.ListComp(elt=item) if way not in ((), INSIDE):
                    stack.append((here, item, _past(way)))
                case _:
                    return False
        return bool(values)

    def is_text(self, file: File, node: ast.expr | None, depth: int = 0) -> bool:
        """A string, what is added to or put in one, what a method that gives text gives, or a function that returns
        only such."""
        if depth > DEEPEST:
            return False
        match node:
            case ast.Constant(value=str() | bytes()) | ast.JoinedStr():
                return True
            case ast.Name() | ast.Attribute():
                found = [f.values.get(name, []) and (f, f.values[name]) for f, name in self._named(file, node)]
                return bool(found) and all(
                    one and all(self.is_text(one[0], value, depth + 1) for value in one[1]) for one in found
                )
            case ast.BinOp(left=left, op=ast.Mod()):
                return self.is_text(file, left, depth + 1)
            case ast.BinOp(left=left, op=ast.Add(), right=right):
                return self.is_text(file, left, depth + 1) or self.is_text(file, right, depth + 1)
            case ast.Call(func=ast.Attribute(attr=attr)) if attr in TEXTS:
                return True
            case ast.Call(func=func):
                found = [(f, f.defs.get(name)) for f, name in self._named(file, func)]
                return bool(found) and all(self._gives_text(f, function, depth + 1) for f, function in found)
        return False

    def _gives_text(self, file: File, function: ast.AST | None, depth: int) -> bool:
        if not isinstance(function, ast.FunctionDef) or function.decorator_list:
            return False
        mine = [n for s in function.body for n in _of_function(s)]
        given = [n.value for n in mine if isinstance(n, (ast.Return, ast.Yield, ast.YieldFrom))]
        local = _locals(function)
        named = any(n.id in local for v in given if isinstance(v, ast.BinOp | ast.Name) for n in _names(v))
        return bool(given) and not named and all(self.is_text(file, value, depth) for value in given)

    def _named(self, file: File, node: ast.expr) -> list[tuple[File, str]]:
        """(the file of gate/, its top-level name) an expression names, through the file's imports."""
        head, _, rest = chain_of(node).partition(".")
        if not head:
            return []
        named = file.names.get(head) or ({f"{file.module}.{head}"} if head in file.top else set())
        found = [self.tree.module_of(c) for n in named for c in self.tree.canonical(f"{n}.{rest}" if rest else n)]
        return [(f, names[0]) for f, names in found if f is not None and len(names) == 1]


def _past(way: Way) -> Way:
    """The way on from an item of a collection. A step to an attribute is none of the collection's, so it is an item's:
    the step to the item was lost where a loop unpacks it."""
    return way if way[0] != ITEM else way[1:] or INSIDE


def _stripped(node: ast.expr, way: Way) -> tuple[ast.expr | None, Way]:
    """(the value an expression is a part of, the way from it to the part); None for `rows[:]`, a new list of the
    same items."""
    while isinstance(node, (ast.Attribute, ast.Subscript)) and not _is_class(node):
        if isinstance(node, ast.Subscript) and isinstance(node.slice, ast.Slice):
            if not way:
                return None, way
        else:
            way = (node.attr if isinstance(node, ast.Attribute) else ITEM, *way)
        node = node.value
    return node, way


def _names(node: ast.AST) -> list[ast.Name]:
    return [n for n in ast.walk(node) if isinstance(n, ast.Name)]


class Values:
    """Where a value comes from, over every file: through names, attributes, parameters, calls and collections."""

    def __init__(self, tree: Tree, reaches: Mapping[str, Reach]) -> None:
        self.reaches = reaches
        self.constants = Constants(tree)
        self.changes_of: dict[ast.AST, set[tuple[str, Way, bool]]] = {}
        self.returned: dict[tuple[ast.AST, Way, bool], list[str | Given]] = {}
        self.methods: dict[str, list[tuple[Reach, ast.AST]]] = defaultdict(list)  # those of test code, by name
        self.local: dict[tuple[str, str], list[ast.AST]] = defaultdict(list)  # (module, name) -> defs in functions
        self.attributes: dict[tuple[ast.ClassDef, str], list[Attribute]] = defaultdict(list)
        self.heirs: dict[ast.ClassDef, set[ast.ClassDef]] = defaultdict(set)
        self.families: dict[ast.ClassDef, list[ast.ClassDef]] = {}
        self.depth = 0  # calls of the walk under way, one inside another
        self.unfollowed: dict[ast.AST, Reach] = {}  # each value the walk did not follow, as it lies too far
        for module, reach in reaches.items():
            for node in reach.file.nodes if reach.file.test else ():
                parent = reach.file.parent.get(node)
                if isinstance(node, FUNCTIONS) and isinstance(parent, ast.ClassDef):
                    self.methods[node.name].append((reach, node))
                elif isinstance(node, FUNCTIONS) and not isinstance(parent, ast.Module):
                    self.local[module, node.name].append(node)
                elif isinstance(node, ast.Assign) and isinstance(node.value, ast.Lambda):
                    for target in node.targets:
                        self.local[module, chain_of(target)].append(node.value)
                elif isinstance(node, ast.ClassDef):
                    self._read_class(reach, node)

    def _read_class(self, reach: Reach, cls: ast.ClassDef) -> None:
        self.families[cls] = [base for _, base in reach.tree.family(reach.file, cls)]
        for base in self.families[cls]:
            self.heirs[base].add(cls)
        for statement in cls.body:
            if isinstance(statement, (ast.Assign, ast.AnnAssign)):
                self._assigned(reach, cls, statement, "", True)
        for method in (s for s in cls.body if isinstance(s, FUNCTIONS)):
            first = _receiver(reach.file, method)
            for node in ast.walk(method) if first else ():
                if isinstance(node, (ast.Assign, ast.AnnAssign)):
                    self._assigned(reach, cls, node, first, _is_classmethod(method))
                match node:
                    case ast.Call(
                        func=ast.Attribute(value=ast.Attribute(value=ast.Name(id=name), attr=held), attr=attr)
                    ) if name == first and attr in MUTATORS:
                        for value in put_in(attr, node):
                            self.attributes[cls, held].append(Attribute(reach, cls, value, PUT, False))

    def _assigned(self, reach: Reach, cls: ast.ClassDef, node: ast.AST, first: str, of_class: bool) -> None:
        if node.value is None:
            return
        for target in node.targets if isinstance(node, ast.Assign) else [node.target]:
            for part, way in _parts(target):
                match part:
                    case ast.Attribute(value=ast.Name(id=name), attr=attr) if name == first:
                        self.attributes[cls, attr].append(Attribute(reach, cls, node.value, way, of_class))
                    case ast.Name(id=attr) if not first:
                        self.attributes[cls, attr].append(Attribute(reach, cls, node.value, way, of_class))

    # What changes an object.

    def changes(self, reach: Reach, node: ast.AST) -> Iterator[Change]:
        """Each object a node changes in place, itself or through a function it calls."""
        match node:
            case ast.Attribute(value=value, ctx=ast.Store() | ast.Del()):
                yield Change(value, (), True)
            case ast.Subscript(value=value, ctx=ast.Store() | ast.Del()):
                yield Change(value, (), True)
            case ast.Attribute(value=value, attr=attr) if attr in MUTATORS | STREAMS:
                yield Change(value, (), False)  # called here, or handed to what calls it: `addCleanup(SEEN.clear)`
            case ast.AugAssign(target=ast.Name() | ast.Attribute() as target):
                yield Change(target, (), False)
            case ast.Call(func=func, args=[first, *rest]):
                names = reach.stands_for(func) or {chain_of(func)}
                if names & (SETTERS | CHANGERS):
                    yield Change(first, (), bool(names & SETTERS))
                if names == {"getattr"} and rest and constant_text(rest[0]) in MUTATORS:
                    yield Change(first, (), False)
        if isinstance(node, ast.Call):
            for callee, function, first in self.called(reach, node.func):
                changed = self.changes_to_parameters(callee, function)
                for name, value, step in _given(node, function, first) if changed else ():
                    yield from (Change(value, _joined(step, way), sets) for p, way, sets in changed if p == name)
            yield from self._handed_on(reach, node)

    def _handed_on(self, reach: Reach, call: ast.Call) -> Iterator[Change]:
        """What a call changes through a function it is given, beside it: `map(fill, rows)`, `addCleanup(fill, ROWS)`.
        Which value the function gets, and whether whole or by its items, is not known."""
        values = [*call.args, *(k.value for k in call.keywords)]
        for k, value in enumerate(values):
            if not isinstance(value, (ast.Name, ast.Attribute)):
                continue
            for callee, function, _ in self.called(reach, value):
                ways = {(way, sets) for _, way, sets in self.changes_to_parameters(callee, function)}
                for other in values[:k] + values[k + 1 :]:
                    yield from (
                        Change(other, inner, sets) for way, sets in sorted(ways) for inner in (way, (ITEM, *way))
                    )

    def changes_to_parameters(self, reach: Reach, function: ast.AST) -> set[tuple[str, Way, bool]]:
        """(a parameter a function changes, the way to what it changes, whether it sets an attribute or an item)."""
        if function in self.changes_of:
            return self.changes_of[function]
        self.changes_of[function] = set()  # a recursive call adds nothing of its own
        if self.depth >= WALK:
            self.unfollowed.setdefault(function, reach)
            return set()
        self.depth += 1
        try:
            found = {
                (source.name, source.way, change.sets)
                for node in ast.walk(function)
                for change in self.changes(reach, node)
                for source in self.sources(reach, change.node, change.way, change.sets, set())
                if isinstance(source, Given) and source.function is function
            }
        finally:
            self.depth -= 1
        self.changes_of[function] = found
        return found

    def called(self, reach: Reach, func: ast.expr) -> Iterator[tuple[Reach, ast.AST, int]]:
        """(where it is, a function the call may run, the position of its first argument): a function, a class's
        `__init__`, or a method of `self` or of an object a class of gate/ makes in sight."""
        if isinstance(func, ast.Lambda):
            yield reach, func, 0
            return
        if isinstance(func, ast.Attribute) and not reach.stands_for(func):
            named = self.methods.get(func.attr, [])
            classes = set()
            if named and chain_of(func.value) in ("self", "cls"):
                classes = {_class_around(reach.file, func)}
            elif named:
                classes = {cls for _, cls in self._classes(reach, func.value)}
            family = {c for cls in classes for c in (*self.families.get(cls, ()), *self.heirs.get(cls, ()))}
            mine = [(r, m) for r, m in named if r.file.parent[m] in family]
            for callee, method in mine or (named if chain_of(func.value) in ("self", "cls") else []):
                static = any(chain_of(d) == "staticmethod" for d in method.decorator_list)
                yield callee, method, 0 if static else 1
            return
        for function in self.local.get((reach.file.module, chain_of(func)), ()) if not reach.stands_for(func) else ():
            yield reach, function, 0
        for callee, function in self.defined(reach, func):
            if isinstance(function, FUNCTIONS):
                yield callee, function, 0
        for _, cls in self._classes(reach, ast.Call(func=func, args=[], keywords=[])):
            named = self.methods.get("__init__", []) if cls in self.families else []
            yield from ((r, m, 1) for r, m in named if r.file.parent[m] in self.families[cls])

    def defined(self, reach: Reach, node: ast.expr) -> list[tuple[Reach, ast.AST]]:
        """The functions and classes of gate/ an expression names, each with the file it is in."""
        chain = chain_of(node)
        dotted = reach.stands_for(node) or ({f"{reach.file.module}.{chain}"} if chain else set())
        found = [reach.tree.module_of(d) for d in sorted(dotted)]
        defined = [(file, file.defs.get(rest[0])) for file, rest in found if file is not None and len(rest) == 1]
        return [(self.reaches[file.module], node) for file, node in defined if node is not None]

    def _classes(self, reach: Reach, node: ast.expr, depth: int = 0) -> list[tuple[Reach, ast.ClassDef]]:
        """The classes of gate/ that make an object: in the call itself, or in what a name or an attribute is given."""
        if depth > DEEPEST:
            return []
        match node:
            case ast.Call(func=func):
                return [(r, c) for r, c in self.defined(reach, func) if isinstance(c, ast.ClassDef)]
            case ast.Name(id=name):
                function = reach.function_of(node)
                given = reach.scope(function).assigned.get(name, []) if function is not None else []
                values = [(reach, v) for v, _ in given] or [(reach, v) for v in reach.file.values.get(name, ()) if v]
            case ast.Attribute(value=ast.Name(id="self" | "cls"), attr=attr):
                cls = _class_around(reach.file, node)
                family = [*self.families.get(cls, ()), *self.heirs.get(cls, ())]
                values = [(a.reach, a.value) for c in family for a in self.attributes.get((c, attr), ()) if not a.way]
            case _:
                return []
        return [pair for where, value in values for pair in self._classes(where, value, depth + 1)]

    # The walk.

    def sources(
        self, reach: Reach, node: ast.expr, way: Way, sets: bool, seen: set[tuple[ast.AST, str, Way]]
    ) -> Iterator[str | Given]:
        """Each shared value, by the name the module has for it, and each parameter that `way` from an expression's
        value may lead to. A name is followed once for each way: what it was given has been looked at whole.

        What only hands a value on (`a or b`, `a if c else b`, `(a := b)`, `*a`, `await a`) is followed in the one
        call, so a long chain of such costs no depth. The walk goes WALK calls deep at most: a value further away is
        kept in `unfollowed`, which the rule refuses, as Python's own limit on depth would end the walk."""
        if self.depth >= WALK:
            self.unfollowed.setdefault(node, reach)
            return
        self.depth += 1
        try:
            pending = [(node, way)]
            while pending:
                node, way = _stripped(*pending.pop())
                if node is None:
                    continue
                way = way[:DEEPEST]
                if _is_class(node):
                    yield from self._class(reach, node, way, sets)
                    continue
                match node:
                    case ast.BoolOp(values=values):
                        pending += [(value, way) for value in reversed(values)]
                    case ast.IfExp(body=body, orelse=orelse):
                        pending += [(orelse, way), (body, way)]
                    case ast.NamedExpr(value=value) | ast.Starred(value=value) | ast.Await(value=value):
                        pending.append((value, way))
                    case ast.Name():
                        yield from self._name(reach, node, way, sets, seen)
                    case ast.List() | ast.Tuple() | ast.Set() | ast.Dict():
                        for item, spread in _items(node) if way else ():
                            yield from self.sources(reach, item, way if spread else way[1:], sets, seen)
                    case (
                        ast.ListComp(elt=item)
                        | ast.SetComp(elt=item)
                        | ast.GeneratorExp(elt=item)
                        | ast.DictComp(value=item)
                    ):
                        if way:
                            yield from self.sources(reach, item, way[1:], sets, seen)
                    case ast.BinOp(left=left, right=right) if way:  # a sum of lists holds the items of both
                        yield from self.sources(reach, left, way, sets, seen)
                        yield from self.sources(reach, right, way, sets, seen)
                    case ast.Call():
                        yield from self._result(reach, node, way, sets, seen)
        finally:
            self.depth -= 1

    def too_far(self) -> Iterator[Finding]:
        """Each value the walk did not follow: what it would have found there is not known, so the rule refuses."""
        for node, reach in self.unfollowed.items():
            yield reach.finding(node, "7", TOO_FAR)

    def given_as_it_is(self, reach: Reach, node: ast.expr) -> str | None:
        """`f()` when an object is what a call gives, or a part of it, and f, a function of test code, gives back a
        value of test code as it is: a top-level name of its module, or an attribute of one (`support_b.PATH`). Every
        call gets the one value, so the rule cannot hold it new for each call, whatever it takes the value to be."""
        node, _ = _stripped(node, ())
        if not isinstance(node, ast.Call):
            return None
        for callee, function, _ in self.called(reach, node.func):
            if not callee.file.test or not isinstance(function, FUNCTIONS):
                continue
            local = _locals(function)
            for n in (n for statement in function.body for n in _of_function(statement)):
                name, *steps = chain_of(n.value).split(".") if isinstance(n, ast.Return) and n.value else [""]
                kept = name and name not in local and name in callee.file.top
                if kept and self._is_test_value(callee, name, tuple(steps)):
                    return f"{function.name}()"
        return None

    def _class(self, reach: Reach, node: ast.expr, way: Way, sets: bool) -> Iterator[str]:
        """The class of an instance, by its name when the instance is the method's own and no function makes the class:
        every test shares it. The class of any other instance counts when an attribute is set on it, as the source
        names it: what it is, is not known."""
        instance = node.args[0] if isinstance(node, ast.Call) else getattr(node, "value", node)
        method = _method_around(reach.file, node)
        first = _receiver(reach.file, method) if method is not None else ""
        if method is None or chain_of(instance) not in {"self", "cls", "__class__", first}:
            if sets:
                yield ast.unparse(node)
            return
        cls = reach.file.parent[method]
        if way and is_dunder(way[0]) and not sets:
            return  # `type(self).__name__`: text
        if not _in_function(reach.file, cls) and (sets or not self._is_constant_attribute(cls, way)):
            yield cls.name

    def _name(self, reach: Reach, root: ast.Name, way: Way, sets: bool, seen: set) -> Iterator[str | Given]:
        scope, child, own = reach.file.parent.get(root), root, False
        while scope is not None:
            if isinstance(scope, COMPREHENSIONS):
                own = own or any(
                    isinstance(n, ast.Name) and n.id == root.id for g in scope.generators for n in ast.walk(g.target)
                )
            outside = child in (getattr(scope, "args", None), *getattr(scope, "decorator_list", ()))  # a default
            runs = isinstance(scope, (*FUNCTIONS, ast.Lambda)) and not outside
            if runs and (own or root.id in _locals(scope)):
                yield from self._local(reach, scope, root.id, way, sets, seen)
                return
            scope, child = reach.file.parent.get(scope), scope
        if root.id in reach.modules and not way:
            return  # a store on the module itself is clause 2's
        if self._can_change(reach, root.id, way) and (sets or self._is_test_value(reach, root.id, way)):
            yield root.id if root.id not in reach.modules or way[0] == ITEM else f"{root.id}.{way[0]}"

    def _can_change(self, reach: Reach, name: str, way: Way) -> bool:
        """Whether a top-level name may lead to a value that changes: no text or number, nor one in a tuple."""
        if name not in reach.file.names:
            return name in reach.file.top and not self.constants.holds(reach.file, reach.file.values.get(name, []), way)
        steps = way[: way.index(ITEM)] if ITEM in way else way
        for target in sorted(reach.file.names[name]):
            for dotted in reach.tree.canonical(".".join([target, *steps])):
                file, rest = reach.tree.module_of(dotted)
                values = file.values.get(rest[0], []) if file is not None and rest else []
                if file is None or not self.constants.holds(file, values, (*rest[1:], *way[len(steps) :])):
                    return True
        return False

    @staticmethod
    def _is_test_value(reach: Reach, name: str, way: Way) -> bool:
        """A top-level name is a value of test code, or the process's environment: a product module's own state is not
        this clause's."""
        if name not in reach.file.names:
            return bool(way) or name not in reach.file.defs
        steps = way[: way.index(ITEM)] if ITEM in way else way
        named = {c for target in reach.file.names[name] for c in reach.tree.canonical(".".join([target, *steps]))}
        modules = {dotted: within(dotted, (*reach.tree.tests, "os.environ")) for dotted in named}
        return any(module and (dotted != module or module == "os.environ") for dotted, module in modules.items())

    def _local(
        self, reach: Reach, function: ast.AST, name: str, way: Way, sets: bool, seen: set
    ) -> Iterator[str | Given]:
        """What a function gives one of its names: a default, each value assigned, an item of what a loop goes over,
        and what is put in it. A method's first parameter is its instance or its class."""
        if _receiver(reach.file, function) == name:
            yield from self._member(reach, function, way, sets, seen)
            return
        if (function, name, way) in seen:
            return
        seen.add((function, name, way))
        found = False
        for source in self._local_sources(reach, function, name, way, sets, seen):
            found = found or isinstance(source, str)
            yield source
        if sets and not found and name in ("self", "cls") and _binds_itself(function, name):
            yield name  # it stands for the class when what it was given is not known

    def _local_sources(
        self, reach: Reach, function: ast.AST, name: str, way: Way, sets: bool, seen: set
    ) -> Iterator[str | Given]:
        scope, a = reach.scope(function), function.args
        if any(p.arg == name for p in ast.walk(a) if isinstance(p, ast.arg)):
            yield Given(function, name, way)
        positional = [p.arg for p in (*a.posonlyargs, *a.args)]
        defaults = [*zip(reversed(positional), reversed(a.defaults), strict=False)]
        defaults += [(p.arg, value) for p, value in zip(a.kwonlyargs, a.kw_defaults, strict=True) if value is not None]
        for value in (value for parameter, value in defaults if parameter == name):
            yield from self.sources(reach, value, way, sets, seen)
            if _is_made(value) and not _in_function(reach.file, function):
                yield name  # made once, with the function: every call that gives nothing has the same one
        for value, iterated in scope.assigned.get(name, []):
            yield from self.sources(reach, value, (ITEM, *way) if iterated else way, sets, seen)
        for value in scope.holds.get(name, []) if way else ():
            yield from self.sources(reach, value, way[1:], sets, seen)

    def _member(self, reach: Reach, method: ast.AST, way: Way, sets: bool, seen: set) -> Iterator[str | Given]:
        """A method's `self` or `cls`: the value of an attribute of it, or the class an attribute is set on."""
        cls = reach.file.parent[method]
        if way:
            yield from self._attribute(cls, way, sets, seen, method)
        elif sets and _is_classmethod(method) and not self._sets_the_class_up(reach.file, method):
            yield from [] if _in_function(reach.file, cls) else [cls.name]

    @staticmethod
    def _sets_the_class_up(file: File, method: ast.AST) -> bool:
        """A class method unittest runs once for the class, or one that only such methods name."""
        if method.name in CLASS_SET_UP:
            return True
        named = [n for n in file.nodes if isinstance(n, ast.Attribute) and n.attr == method.name]
        around = [_method_around(file, n) for n in named]
        return bool(named) and all(m is not None and m.name in CLASS_SET_UP for m in around)

    def _attribute(
        self, cls: ast.ClassDef, way: Way, sets: bool, seen: set, method: ast.AST | None = None
    ) -> Iterator[str | Given]:
        """An attribute of an instance: what its class, a base or an heir of it gives it. A value the class itself
        holds is every instance's, unless a set-up, or the method, first gives the instance one of its own."""
        name, rest = way[0], way[1:]
        if (cls, name, rest) in seen:
            return
        seen.add((cls, name, rest))
        family = {c for heir in {cls, *self.heirs.get(cls, ())} for c in self.families.get(heir, [heir])}
        for callee, function in self.methods.get(name, ()):
            if callee.file.parent[function] in family and any(
                chain_of(d) == "property" for d in function.decorator_list
            ):
                yield from (s for s in self.returns(callee, function, rest, sets) if isinstance(s, str))
        given = [a for c in family for a in self.attributes.get((c, name), [])]
        for attribute in sorted(given, key=lambda a: (a.reach.file.module, a.value.lineno, a.value.col_offset)):
            if attribute.way == PUT and not rest:
                continue  # it is the value that changes, not what is put in it
            way = _joined(attribute.way, rest)
            yield from self.sources(attribute.reach, attribute.value, way, sets, seen)
            if attribute.of_class and not self._is_renewed(cls, name, method) and self._is_kept(attribute, way):
                yield f"{attribute.cls.name}.{name}"

    def _is_kept(self, attribute: Attribute, way: Way) -> bool:
        """A value that can change, made once with a class that no function makes; a dataclass's field is made for each
        instance."""
        file, value = attribute.reach.file, attribute.value
        field = isinstance(value, ast.Call) and "dataclasses.field" in attribute.reach.stands_for(value.func)
        fixed = field or not _is_made(value) or self.constants.holds(file, [value], way)
        return not fixed and not _in_function(file, attribute.cls)

    def _is_renewed(self, cls: ast.ClassDef, name: str, method: ast.AST | None) -> bool:
        methods = [s for c in self.families.get(cls, [cls]) for s in c.body if isinstance(s, FUNCTIONS)]
        for function in (*(m for m in methods if m.name in INSTANCE_SET_UP), *([method] if method else [])):
            first = [p.arg for p in (*function.args.posonlyargs, *function.args.args)][:1]
            for statement in _run_always(function.body):
                targets = statement.targets if isinstance(statement, ast.Assign) else []
                targets = [statement.target] if isinstance(statement, ast.AnnAssign) and statement.value else targets
                same = isinstance(getattr(statement, "value", None), (ast.Attribute, ast.BoolOp, ast.IfExp))
                if same and any(isinstance(n, ast.Attribute) and n.attr == name for n in ast.walk(statement.value)):
                    continue  # it may be the class's own still
                if any(chain_of(part) == f"{''.join(first)}.{name}" for t in targets for part, _ in _parts(t)):
                    return True
        return False

    def _is_constant_attribute(self, cls: ast.ClassDef, way: Way) -> bool:
        """`type(self).n` whose every value is a constant: `+=` on a name given it makes a new one."""
        given = [a for c in self.families.get(cls, [cls]) for a in self.attributes.get((c, way[0]), [])] if way else []
        return len(way) == 1 and bool(given) and all(self.constants.holds(a.reach.file, [a.value]) for a in given)

    def _result(self, reach: Reach, call: ast.Call, way: Way, sets: bool, seen: set) -> Iterator[str | Given]:
        """What a call gives: a new collection, an item, a class's instance, or what a function of gate/ returns."""
        func, values = call.func, [*call.args, *(k.value for k in call.keywords)]
        names = reach.stands_for(func) or {chain_of(func)}
        paired = names & PAIRS or (isinstance(func, ast.Attribute) and func.attr == "items")
        ways = [way, way[1:]] if paired and len(way) > 1 else [way] if way else []  # through the pair, or past it
        if names & COLLECTIONS:
            for value, inner in ((value, inner) for value in call.args for inner in ways):
                yield from self.sources(reach, value, inner, sets, seen)
            for keyword in call.keywords if way else ():  # `dict(a=ROWS)`, or an option
                yield from self.sources(reach, keyword.value, way[1:] if keyword.arg else way, sets, seen)
            return
        if names == {"getattr"} and len(call.args) > 1:
            name = constant_text(call.args[1]) or ITEM
            yield from self.sources(reach, call.args[0], (name, *way), sets, seen)
            return
        if "dataclasses.field" in names:
            for keyword in (k for k in call.keywords if k.arg == "default"):
                yield from self.sources(reach, keyword.value, way, sets, seen)
            return
        if names & ITEMS:
            for k, value in enumerate(values):
                whole = k > 0 or (
                    len(call.args) > 1 and names <= {"max", "min"}
                )  # one of what is given, or the default
                yield from self.sources(reach, value, way if whole else (ITEM, *way), sets, seen)
            return
        if isinstance(func, ast.Attribute) and func.attr in TAKEN | COLLECTED:
            if func.attr in TAKEN:
                yield from self.sources(reach, func.value, (ITEM, *way), sets, seen)
                for value in call.args[1:]:
                    yield from self.sources(reach, value, way, sets, seen)
            for inner in ways if func.attr in COLLECTED else ():
                yield from self.sources(reach, func.value, inner, sets, seen)
        for callee, function, first in self.called(reach, func):
            for source in self.returns(callee, function, way, sets):
                if isinstance(source, Given) and source.function is function:
                    yield from self._from_call(reach, call, function, first, source, sets, seen)
                else:
                    yield source
        for _, cls in self._classes(reach, call) if way and way[0] != ITEM else ():
            for source in self._attribute(cls, way, sets, seen):
                if not isinstance(source, Given):
                    yield source
                for _, function, first in self.called(reach, func) if isinstance(source, Given) else ():
                    yield from self._from_call(reach, call, function, first, source, sets, seen)

    def _from_call(
        self, reach: Reach, call: ast.Call, function: ast.AST, first: int, source: Given, sets: bool, seen: set
    ) -> Iterator[str | Given]:
        """The sources of what a call gives the parameter that a source is."""
        for name, value, step in _given(call, function, first) if source.function is function else ():
            if name == source.name:
                yield from self.sources(reach, value, _joined(step, source.way), sets, seen)

    def returns(self, reach: Reach, function: ast.AST, way: Way, sets: bool) -> list[str | Given]:
        """The sources of what a function returns or yields; its own name when it is cached, so every call gets one
        value."""
        key = (function, way, sets)
        if key in self.returned:
            return self.returned[key]
        self.returned[key] = []  # a recursive call adds nothing of its own
        if isinstance(function, ast.Lambda):
            given = [(function.body, way)]
        else:
            decorators = [chain_of(d.func if isinstance(d, ast.Call) else d) for d in function.decorator_list]
            if any(d.endswith("cache") for d in decorators):
                self.returned[key] = [f"{function.name}()"]
                return self.returned[key]
            mine = [n for s in function.body for n in _of_function(s)]
            given = [(n.value, way) for n in mine if isinstance(n, (ast.Return, ast.YieldFrom)) and n.value is not None]
            given = [(value, inner) for value, inner in given if not _is_no_collection(function, value)]
            given += [(n.value, way[1:]) for n in mine if isinstance(n, ast.Yield) and n.value is not None]
        seen: set = set()
        found = (s for value, inner in given for s in self.sources(reach, value, inner, sets, seen))
        self.returned[key] = list(dict.fromkeys(found))  # each once: functions that call two others would double it
        return self.returned[key]


def _joined(step: Way, way: Way) -> Way:
    """The way from a value to what `way` leads to from an object, when the object is `step` inside the value, or holds
    the value as an item."""
    return way[1:] if step == PUT else (*step, *way)


def _given(call: ast.Call, function: ast.AST, first: int) -> Iterator[tuple[str, ast.expr, Way]]:
    """(the parameter, the value a call gives it, the step from the value to what the parameter is), the call's first
    value going to the parameter at `first`."""
    a = function.args
    positional = [p.arg for p in (*a.posonlyargs, *a.args)][first:]
    spread = next((k for k, value in enumerate(call.args) if isinstance(value, ast.Starred)), len(call.args))
    for k, value in enumerate(call.args):
        item = isinstance(value, ast.Starred)
        node = value.value if item else value
        # from the first `*` on, how many values stand before one is not known: it may go to any parameter there
        for name in positional[spread:] if k >= spread else positional[k : k + 1]:
            yield name, node, (ITEM,) if item else ()
        if a.vararg is not None and (k >= spread or k >= len(positional)):
            yield a.vararg.arg, node, () if item else PUT
    named = {p.arg for p in (*a.posonlyargs, *a.args, *a.kwonlyargs)}
    for keyword in call.keywords:
        if keyword.arg in named:
            yield keyword.arg, keyword.value, ()
        elif keyword.arg is None:
            yield from ((name, keyword.value, (ITEM,)) for name in sorted(named))
        elif a.kwarg is not None:
            yield a.kwarg.arg, keyword.value, PUT


def _parts(target: ast.expr) -> Iterator[tuple[ast.expr, Way]]:
    """(each target an assignment has, the way to its value): an item of it for one in a tuple."""
    if isinstance(target, (ast.Tuple, ast.List)):
        for part in target.elts:
            yield from ((p, (ITEM, *way)) for p, way in _parts(part.value if isinstance(part, ast.Starred) else part))
    else:
        yield target, ()


def _items(node: ast.expr) -> list[tuple[ast.expr, bool]]:
    """(what a display holds, whether it is spread in it, `*a` or `**a`), at any depth of displays: which of them a
    name is given is not followed."""
    found, displays = [], [node]
    while displays:  # each display's items, then those of each display among them, in order
        display = displays.pop()
        if isinstance(display, ast.Dict):
            held = [(value, key is None) for key, value in zip(display.keys, display.values, strict=True)]
        else:
            held = [(i.value, True) if isinstance(i, ast.Starred) else (i, False) for i in display.elts]
        found += held
        displays += reversed([item for item, _ in held if isinstance(item, DISPLAYS)])
    return found


DISPLAYS = (ast.List, ast.Tuple, ast.Set, ast.Dict)


def _is_class(node: ast.expr) -> bool:
    """`type(x)`, `x.__class__` or `__class__`."""
    match node:
        case ast.Attribute(attr="__class__") | ast.Name(id="__class__"):
            return True
        case ast.Call(func=ast.Name(id="type"), args=[_]):
            return True
    return False


def _is_no_collection(function: ast.AST, value: ast.expr) -> bool:
    """A name a function returns at its end after it returned for a dict and for a list: how a copy ends, at text and
    numbers."""
    tested = set()
    for statement in function.body:
        match statement:
            case ast.If(
                test=ast.Call(func=ast.Name(id="isinstance"), args=[ast.Name(id=name), kinds]), body=[*_, ast.Return()]
            ) if isinstance(value, ast.Name) and name == value.id:
                tested |= {chain_of(kind) for kind in (kinds.elts if isinstance(kinds, ast.Tuple) else [kinds])}
            case ast.Return(value=last) if last is value:
                return tested >= {"dict", "list"}
    return False


def _is_made(value: ast.expr) -> bool:
    """A value made where it stands, that can change: a display that is no tuple, a comprehension or a call."""
    return isinstance(value, (ast.List, ast.Dict, ast.Set, ast.Call, *COMPREHENSIONS))


def _is_classmethod(method: ast.AST) -> bool:
    return method.name == "__new__" or any(chain_of(d) == "classmethod" for d in method.decorator_list)


def _receiver(file: File, function: ast.AST) -> str:
    """A method's name for its instance or its class: its first parameter, which nothing in it binds again; "" for a
    static method and any other function. A local of the same name holds whatever it was given."""
    if not isinstance(function, FUNCTIONS) or not isinstance(file.parent.get(function), ast.ClassDef):
        return ""
    first = next((a.arg for a in (*function.args.posonlyargs, *function.args.args)), "")
    static = any(chain_of(d) == "staticmethod" for d in function.decorator_list)
    return "" if static or _binds_itself(function, first) else first


def _binds_itself(function: ast.AST, name: str) -> bool:
    """Whether anything in a function's body binds a name, a parameter apart: in a scope inside it too."""
    return any(
        name in (getattr(node, "name", None), getattr(node, "asname", None), getattr(node, "rest", None))
        or (isinstance(node, ast.Name) and node.id == name and not isinstance(node.ctx, ast.Load))
        for statement in (function.body if isinstance(function, FUNCTIONS) else [function.body])
        for node in ast.walk(statement)
    )


def _locals(function: ast.AST) -> set[str]:
    """The names a function binds, an import apart: it binds what every module shares."""
    names = {a.arg for a in ast.walk(function.args) if isinstance(a, ast.arg)}
    for s in function.body if isinstance(function, FUNCTIONS) else [function.body]:
        names |= {name for name, node in bindings(s) if not isinstance(node, ast.alias)}
    return names


def _in_function(file: File, node: ast.AST) -> bool:
    """Whether a function or a lambda makes a node, so that each call has its own."""
    while (node := file.parent.get(node)) is not None:
        if isinstance(node, (*FUNCTIONS, ast.Lambda)):
            return True
    return False


def _class_around(file: File, node: ast.AST) -> ast.ClassDef | None:
    while node is not None and not isinstance(node, ast.ClassDef):
        node = file.parent.get(node)
    return node


def _method_around(file: File, node: ast.AST) -> ast.AST | None:
    """The method of a class a node stands in, at any depth of functions."""
    while (node := file.parent.get(node)) is not None:
        if isinstance(node, FUNCTIONS) and isinstance(file.parent.get(node), ast.ClassDef):
            return node
    return None


def _of_function(node: ast.AST) -> Iterator[ast.AST]:
    """A function's own nodes, those of a function inside it left out."""
    stack = [node]
    while stack:
        n = stack.pop()
        if not isinstance(n, (*FUNCTIONS, ast.Lambda, ast.ClassDef)):
            yield n
            stack += ast.iter_child_nodes(n)


def _run_always(body: list[ast.stmt]) -> Iterator[ast.stmt]:
    """A body's statements that run whenever it does, those of a `with` too."""
    for statement in body:
        yield statement
        if isinstance(statement, (ast.With, ast.AsyncWith)):
            yield from _run_always(statement.body)


class Shared:
    """Clause 7 over one test module: what its functions change that its tests share."""

    def __init__(self, reach: Reach, values: Values) -> None:
        self.reach, self.file, self.values = reach, reach.file, values

    def shared(self) -> Iterator[Finding]:
        for node in self.file.nodes:
            if isinstance(node, ast.Global):
                yield from (self._shared(node, name) for name in node.names)
                continue
            stream = isinstance(node, ast.Attribute) and node.attr in STREAMS
            for change in self.values.changes(self.reach, node):
                if not _in_function(self.file, node) or (stream and not self._is_made_by_a_call(change.node)):
                    continue
                # closed once read: the walk counts its depth while a call of it is open
                with contextlib.closing(
                    self.values.sources(self.reach, change.node, change.way, change.sets, set())
                ) as walk:
                    name = next((source for source in walk if isinstance(source, str)), None)
                in_place = change.sets or (isinstance(node, ast.Attribute) and node.attr in MUTATORS)
                if name is None and in_place:
                    name = self.values.given_as_it_is(self.reach, change.node)
                if name is not None:
                    yield self._shared(node, name)
        for name, value in self._kept_values():
            if self._iterates(value):
                text = "holds an iterator, which the first test that reads it uses up; make it a list or a tuple"
                yield self.reach.finding(value, "7", f"{name} {text}")
        yield from self._left_on()

    def _kept_values(self) -> Iterator[tuple[str, ast.expr]]:
        """(a name, a value a module or a class no function makes gives it); one a tuple of names unpacks is read."""
        yield from ((name, v) for name, values in self.file.values.items() for v in values if v is not None)
        for node in self.file.nodes:
            in_class = isinstance(self.file.parent.get(node), ast.ClassDef) and not _in_function(self.file, node)
            if in_class and isinstance(node, (ast.Assign, ast.AnnAssign)) and node.value is not None:
                targets = node.targets if isinstance(node, ast.Assign) else [node.target]
                yield from ((t.id, node.value) for t in targets if isinstance(t, ast.Name))

    def _iterates(self, value: ast.expr) -> bool:
        match value:
            case ast.GeneratorExp():
                return True
            case ast.List() | ast.Tuple() | ast.Set() | ast.Dict():  # what each display inside holds is among the items
                held = _items(value)
                return any(
                    self._iterates(item) for item, spread in held if not spread and not isinstance(item, DISPLAYS)
                )
            case ast.IfExp(body=body, orelse=orelse):
                return self._iterates(body) or self._iterates(orelse)
            case ast.ListComp(elt=item) | ast.SetComp(elt=item) | ast.DictComp(value=item):
                return self._iterates(item)
            case ast.Call(func=func):
                names = self.reach.stands_for(func)
                if names:
                    known = any(n in ITERATORS or within(n, ("itertools",)) for n in names)
                else:
                    known = chain_of(func) in ITERATORS or (isinstance(func, ast.Attribute) and func.attr in ITERATED)
                return known or any(
                    isinstance(n, (ast.Yield, ast.YieldFrom)) and not function.decorator_list
                    for _, function in self.values.defined(self.reach, func)
                    if isinstance(function, FUNCTIONS)
                    for s in function.body
                    for n in _of_function(s)
                )
        return False

    def _left_on(self) -> Iterator[Finding]:
        """What a function starts, or changes for the whole process, and nothing in it or in its class's set-up ends."""
        for node in self.file.nodes:
            if not isinstance(node, ast.Call) or not _in_function(self.file, node):
                continue
            func = node.func
            if isinstance(func, ast.Attribute) and func.attr == "start" and self._is_patch(func.value):
                ends = (n for where in self._places(node) for n in ast.walk(where) if isinstance(n, ast.Attribute))
                stops = (f"{chain_of(func.value) or PATCH}.stop", f"{chain_of(func.value)}.__exit__")
                if not any(n.attr == "stopall" or chain_of(n) in stops for n in ends):
                    text = "is started and never stopped; use it in a `with`, or give its stop to a cleanup"
                    yield self.reach.finding(node, "7", f"this patch {text}")
            for name in sorted(self.reach.stands_for(func) & PROCESS.keys()):
                if not any(self._puts_back(n, PROCESS[name]) for where in self._places(node) for n in ast.walk(where)):
                    text = "changes the whole process and nothing here puts it back; give a cleanup what does"
                    yield self.reach.finding(node, "7", f"{name} {text}")

    def _places(self, node: ast.AST) -> list[ast.AST]:
        """The outermost function a node stands in, and the set-ups and tear-downs of its class and the bases."""
        function = self.reach.function_of(node)
        while (outer := self.reach.function_of(self.file.parent[function])) is not None:
            function = outer
        cls = self.file.parent[function]
        family = self.values.families.get(cls, []) if isinstance(cls, ast.ClassDef) else []
        return [function, *(m for c in family for m in c.body if isinstance(m, FUNCTIONS) and m.name in SET_UPS)]

    def _is_patch(self, node: ast.expr) -> bool:
        match node:
            case ast.Call(func=func):
                return any(within(n, (PATCH,)) for n in self.reach.stands_for(func))
            case ast.Name(id=name):
                given = [v for v, _ in self.reach.scope(self.reach.function_of(node)).assigned.get(name, [])]
            case ast.Attribute(attr=attr):
                given = self.reach.kept.get(attr, [])
            case _:
                return False
        return any(isinstance(n, ast.Call) and self._is_patch(n) for value in given for n in ast.walk(value))

    def _puts_back(self, node: ast.AST, name: str) -> bool:
        """The function is given to a cleanup, called in a `finally`, or entered by a `with`."""
        match node:
            case ast.Call(func=ast.Attribute(attr=attr), args=args) if attr in CLEANUPS | {"enterContext"}:
                return any(name in self._stands_for(a.func if isinstance(a, ast.Call) else a) for a in args[:1])
            case ast.Try(finalbody=body):
                return any(
                    isinstance(n, ast.Call) and name in self._stands_for(n.func) for s in body for n in ast.walk(s)
                )
            case ast.With(items=items) | ast.AsyncWith(items=items):
                entered = (i.context_expr for i in items)
                return any(isinstance(e, ast.Call) and name in self._stands_for(e.func) for e in entered)
        return False

    def _stands_for(self, node: ast.AST) -> set[str]:
        return self.reach.stands_for(node) if isinstance(node, (ast.Name, ast.Attribute)) else set()

    def _shared(self, node: ast.AST, name: str) -> Finding:
        text = f"{name} is shared by the module's tests; each test owns its world (testing.md rule 3)"
        return self.reach.finding(node, "7", text)

    def _is_made_by_a_call(self, node: ast.expr) -> bool:
        while isinstance(node, (ast.Attribute, ast.Subscript)):
            node = node.value
        made = self.file.values.get(node.id, ()) if isinstance(node, ast.Name) else ()
        return any(isinstance(value, ast.Call) for value in made)
