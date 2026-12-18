"""What test code may find when it looks a member up without naming its class: a name it spells (`case.expected()`,
`getattr(case, "expected")`, `"{0.expected}".format(case)`), or any name at all, when it makes the name as it runs
(`getattr(case, name)`), takes the class of an object, or hands the object to product code. A text that nothing looks up
names nothing. Only an object that may be a test leads to a test: a module, an instance of a fixture class and what
product code gives are none, whatever their names are."""

import ast
import dataclasses
import re
import types
import unittest
from collections.abc import Callable, Collection, Container, Iterator, Mapping

from gate.bench import rename_brings, rename_reach, rename_scopes

FUNCTIONS = (ast.FunctionDef, ast.AsyncFunctionDef)
type Function = ast.FunctionDef | ast.AsyncFunctionDef | ast.Lambda
# No member has one of these names, so no string in the source can be taken for one: a name that test code makes, or a
# product class a test derives from; one that other product code makes, which holds a test's instance only when a test
# hands it over; and one that a standard base of a test's class calls, which is no test's.
ANY_NAME, ANY_IN_PRODUCT, ANY_HELPER = "", "*", "+"
# A field of a format that reads an attribute, `{0.want}` or `{case.rows[0].want!r:>9}`, and each name in it.
_FIELD = re.compile(r"\{\w*((?:\.\w+|\[[^\]]*\])+)[!:}]")
_ATTRIBUTE = re.compile(r"\.(\w+)")

# What gives the class of an object, or every name it has, and what a case of unittest runs: whoever reads one may run
# any test of the class.
HANDS_OUT = frozenset(
    {"__class__", "__dict__", "__init__", "__self__", "__self_class__", "__thisclass__", "_testMethodName"}
)
ABOVE = frozenset({"__base__", "__bases__", "__mro__", "mro"})  # read on a class, each gives classes
TAKES_A_CLASS = frozenset({"assertEqual", "assertIn", "assertIs", "assertIsInstance", "assertIsNot", "assertNotEqual"})
# The builtins that look one attribute up on the object they are given, by the name they are given after it.
LOOKS_UP = ("getattr", "hasattr", "setattr", "delattr")
# What unittest calls later with the arguments it is given after the function: a cleanup that is a builtin of LOOKS_UP
# looks up the one name it is given, and takes no class.
CLEANUPS = ("addCleanup", "addClassCleanup")
STANDARD = frozenset(dir(unittest.TestCase))  # the members unittest gives every test, outside the repository

# What a look-up does, with the source text of the object it looks up on: the look-up names no test, so the text
# says what it is done on. One with no object to quote, `vars()`, says what that may be.
MAKES = "looks up a name it makes on {on}, which may be a test"
TAKES = "takes the class of {on}, which may be a test"
GIVES = "takes {on}, which may give the class of a test"  # `type` or a class handed on as a value
UNSEEN = "what may be a test"
CALLS = "derives from {base}, which may call any member"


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
        if isinstance(inner, FUNCTIONS):
            found.update(map(id, ast.walk(inner.returns)) if inner.returns is not None else ())
            if inner.name == "__init__":
                found |= {id(n) for n in ast.walk(inner) if isinstance(n, ast.Attribute) and n.attr == "__init__"}
    return found


def first_parameter(function: ast.FunctionDef | ast.AsyncFunctionDef | ast.Lambda) -> str:
    return next((argument.arg for argument in (*function.args.posonlyargs, *function.args.args)), "")


def given(target: ast.expr, value: ast.expr | None) -> Iterator[tuple[ast.expr, ast.expr | None]]:
    """Each part of an assignment's target with the expression it takes; None where that is not one expression."""
    match target, value:
        case ((ast.Tuple(elts=targets) | ast.List(elts=targets)), (ast.Tuple(elts=values) | ast.List(elts=values))) if (
            len(targets) == len(values) and not any(isinstance(e, ast.Starred) for e in (*targets, *values))
        ):
            for part, item in zip(targets, values, strict=True):
                yield from given(part, item)
        case ((ast.Tuple(elts=targets) | ast.List(elts=targets)), _):
            for part in targets:
                yield from given(part, None)
        case ast.Starred(value=part), _:
            yield from given(part, None)
        case _:
            yield target, value


def local_values(node: ast.AST) -> dict[str, list[ast.expr | None]]:
    """Each name a function of a node binds, or one inside it, with every value it takes there; None stands for what is
    not followed: a caller's argument, a loop's item, what a `with` gives."""
    found: dict[str, list[ast.expr | None]] = {}
    assigned: set[int] = set()
    for inner in ast.walk(node):
        pairs: list[tuple[ast.expr, ast.expr | None]] = []
        match inner:
            case ast.Assign(targets=targets, value=value):
                pairs = [pair for target in targets for pair in given(target, value)]
            case ast.AnnAssign(target=target, value=value) if value is not None:
                pairs = [(target, value)]
            case ast.NamedExpr(target=target, value=value):
                pairs = [(target, value)]
            case ast.arg(arg=name):
                found.setdefault(name, []).append(None)
            case ast.FunctionDef(name=name) | ast.AsyncFunctionDef(name=name) | ast.ClassDef(name=name):
                found.setdefault(name, []).append(None)
            case ast.ExceptHandler(name=str(name)) | ast.MatchAs(name=str(name)) | ast.MatchStar(name=str(name)):
                found.setdefault(name, []).append(None)
            case ast.MatchMapping(rest=str(name)):
                found.setdefault(name, []).append(None)
            case ast.alias(name=name, asname=asname):
                found.setdefault(asname or name.partition(".")[0], []).append(None)
        for target, value in pairs:
            if isinstance(target, ast.Name):
                found.setdefault(target.id, []).append(value)
                assigned.add(id(target))
        if isinstance(inner, ast.Name) and isinstance(inner.ctx, ast.Store) and id(inner) not in assigned:
            found.setdefault(inner.id, []).append(None)
    return found


def spellings(tree: ast.AST) -> dict[str, list[tuple[ast.AST, ast.AST | None]]]:
    """Each name a module spells, as a name, an attribute, a def or a word of a text, with each place it does and the
    function around that place (None at the module's or a class's level)."""
    found: dict[str, list[tuple[ast.AST, ast.AST | None]]] = {}

    def visit(node: ast.AST, around: ast.AST | None) -> None:
        match node:
            case ast.Name(id=name) | ast.Attribute(attr=name) | ast.FunctionDef(name=name):
                found.setdefault(name, []).append((node, around))
            case ast.AsyncFunctionDef(name=name) | ast.ClassDef(name=name):
                found.setdefault(name, []).append((node, around))
            case ast.Constant(value=str() as text):
                for word in set(re.findall(r"\w+", text)):
                    found.setdefault(word, []).append((node, around))
        inner = node if isinstance(node, (*FUNCTIONS, ast.Lambda)) else around
        for child in ast.iter_child_nodes(node):
            visit(child, inner)

    visit(tree, None)
    return found


@dataclasses.dataclass(frozen=True)
class Read:
    """One look-up of a name: the key of the object that makes it, its line, and what it does when it may find any
    name, "" when it spells the one it finds."""

    user: str
    line: int
    does: str = ""


class Looks:
    """The look-ups of one side's bodies."""

    def __init__(
        self,
        hierarchy: rename_scopes.Hierarchy,
        references: Callable[[str], Mapping[ast.expr, rename_scopes.Reference]],
        nodes: Callable[[str], list[ast.stmt]],
        brings: rename_brings.Brings,
        tests: Callable[[], Container[str]],
    ) -> None:
        self.hierarchy, self.references, self.nodes, self.brings = hierarchy, references, nodes, brings
        self.tests = tests  # the classes unittest runs, and each that one of them derives from, by key
        self._product_methods: frozenset[str] | None = None
        self._read: dict[tuple[int, object], object] = {}  # a node, by id, and a function -> what it gives for it

    def cached[T](self, node: ast.AST, read: Callable[[ast.AST], T]) -> T:
        """read(node), read once."""
        if (id(node), read) not in self._read:
            self._read[id(node), read] = read(node)
        return self._read[id(node), read]

    def local_values(self, node: ast.AST) -> dict[str, list[ast.expr | None]]:
        return self.cached(node, local_values)

    def is_apart(self, module: str, node: ast.AST, value: ast.expr, seen: frozenset[str] = frozenset()) -> bool:
        """Whether an expression in a node is known to give an object that is no test and no test's class: a module, a
        class no test derives from, an instance of one, what product code defines or gives, a literal, or a name that
        takes only such values. What product code was given a test may give it back; that use is counted where the test
        is handed over. seen are the names that are not: each that holds a test here, and each that is being judged."""
        match value:
            case ast.Constant() | ast.JoinedStr() | ast.Tuple() | ast.List() | ast.Set() | ast.Dict():
                return True
            case ast.IfExp(body=first, orelse=second):
                return all(self.is_apart(module, node, part, seen) for part in (first, second))
            case ast.BoolOp(values=parts):
                return all(self.is_apart(module, node, part, seen) for part in parts)
            case ast.Call(func=func):
                return self._makes_what_is_apart(module, func)
            case ast.Attribute(value=ast.Attribute(attr=member), attr="__func__") if member in STANDARD:
                # unittest's method, bound to whatever it is read on, holds a function of unittest's under __func__
                return not self.is_spelled(member, read_only=True) and not self.is_spelled("__getattribute__")
            case ast.Name() | ast.Attribute():
                pass
            case _:
                return False
        reference = self.references(module).get(value)
        if isinstance(reference, rename_scopes.RepoModule):
            return not rename_reach.is_judged(reference.module)
        if isinstance(reference, rename_scopes.Binding) and reference.holder < 0:
            return not rename_reach.is_judged(reference.module) or self._is_fixture(reference)
        if isinstance(reference, rename_scopes.Binding) and isinstance(value, ast.Name):
            values = self.local_values(node).get(value.id, [None])
            receiver = self.hierarchy.receiver_class(reference)
            if receiver is not None and values == [None]:
                return value.id not in seen and self._is_fixture(receiver)
            if values == [None] and isinstance(node, FUNCTIONS) and value.id not in seen:
                return self._is_given_apart(node, value.id)
            return value.id not in seen and all(
                v is not None and self.is_apart(module, node, v, seen | {value.id}) for v in values
            )
        outside = self.brings.named_outside(module, value)
        return outside is not None and isinstance(outside[0], types.ModuleType)

    def _makes_what_is_apart(self, module: str, func: ast.expr) -> bool:
        """Whether a call gives what is_apart knows: an instance of a class that leaves its making to Python, or what
        product code gives."""
        reference = self.references(module).get(func)
        if not isinstance(reference, rename_scopes.Binding) or reference.holder >= 0:
            return False
        if not rename_reach.is_judged(reference.module):
            return True
        return self._is_fixture(reference) and all(
            self.brings.makes_instances(owner) for owner in self.hierarchy.mro(reference)
        )

    def _is_fixture(self, cls: rename_scopes.Binding) -> bool:
        """Whether a reference is to a class that holds no test's object: no class of its resolution order is one that
        unittest runs, or that a test class derives from."""
        return self.hierarchy.is_class(cls) and not any(
            f"{owner.module}:{'.'.join((*owner.scope, owner.name))}" in self.tests()
            for owner in self.hierarchy.mro(cls)
        )

    def _is_attribute_cleanup(self, module: str, call: ast.AST) -> bool:
        """Whether a node is a call of unittest's cleanup, which no module binds anew, with a builtin of LOOKS_UP and
        the object and the name that builtin takes, and no star or keyword: `cls.addClassCleanup(delattr, cls, "n")`."""
        match call:
            case ast.Call(func=ast.Attribute(attr=attr), args=[ast.Name(id=look) as builtin, _, _, *_], keywords=[]):
                if attr not in CLEANUPS or look not in LOOKS_UP or any(isinstance(a, ast.Starred) for a in call.args):
                    return False
                reference = self.references(module).get(builtin)
                is_builtin = isinstance(reference, rename_scopes.Unresolved) and reference.kind == "builtin"
                return is_builtin and not self.is_spelled(attr, read_only=True)
        return False

    def spelled(self, name: str) -> list[tuple[str, ast.AST, ast.AST | None]]:
        """Each place any module spells a name, with the module and the function around the place."""
        modules = sorted(self.hierarchy.index.items())
        return [(module, *place) for module, m in modules for place in self.cached(m.tree, spellings).get(name, [])]

    def is_spelled(self, name: str, read_only: bool = False) -> bool:
        """Whether any module spells a name; with read_only, other than as an attribute that is read: what binds it, a
        name, a def or a text may give it another value."""
        places = (node for _, node, _ in self.spelled(name))
        if not read_only:
            return any(True for _ in places)
        return any(not (isinstance(node, ast.Attribute) and isinstance(node.ctx, ast.Load)) for node in places)

    def _is_given_apart(self, function: Function, name: str) -> bool:
        """Whether a parameter of a function, and no other binding of its name, takes only what is apart: the function
        is a plain def, without a default for it, that each place spelling its name calls, by its name or as a member
        of whatever, and each call gives that parameter an argument known to be apart where the call is, every local
        name there counting as one that may hold a test. A call of a member may give the instance first or not, so
        both of its arguments that may fill the parameter are asked."""
        if not isinstance(function, FUNCTIONS) or function.decorator_list:
            return False
        arguments = function.args
        places = [a.arg for a in (*arguments.posonlyargs, *arguments.args)]
        keyword = name in places[len(arguments.posonlyargs) :] or name in (a.arg for a in arguments.kwonlyargs)
        defaults = [*zip(reversed(places), reversed(arguments.defaults), strict=False)]
        defaults += [(a.arg, d) for a, d in zip(arguments.kwonlyargs, arguments.kw_defaults, strict=True) if d]
        if name in (n for n, _ in defaults) or (name not in places and not keyword):
            return False
        place = places.index(name) if name in places else -1
        calls: list[tuple[str, ast.expr, ast.AST]] = []
        for module, node, around in self.spelled(function.name):
            if node is function:
                continue
            call = next((c for c in ast.walk(around or ast.Module()) if getattr(c, "func", None) is node), None)
            if not isinstance(call, ast.Call) or around is None:
                return False
            if any(isinstance(a, ast.Starred) for a in call.args) or any(k.arg is None for k in call.keywords):
                return False
            shifts = (0, 1) if isinstance(node, ast.Attribute) else (0,)
            given = [call.args[place - shift] for shift in shifts if 0 <= place - shift < len(call.args)]
            given += [k.value for k in call.keywords if k.arg == name and keyword]
            calls += [(module, value, around) for value in given]
        return all(
            self.is_apart(module, around, value, frozenset(self.local_values(around)))
            for module, value, around in calls
        )

    def functions(self, module: str, value: ast.expr) -> list[Function]:
        """The defs and lambdas a value names or is."""
        if isinstance(value, ast.Lambda):
            return [value]
        named = self.hierarchy.denoted(module, value, self.references(module).get(value))
        return [f for n in named if isinstance(n, rename_scopes.Binding) for f in self.object_functions(n)]

    def object_functions(self, one: rename_scopes.Binding) -> list[Function]:
        """The defs of a module-level name or a class's member."""
        nodes = self.nodes(f"{one.module}:{'.'.join((*one.scope, one.name))}") if one.holder < 0 else []
        return [node for node in nodes if isinstance(node, FUNCTIONS)]

    def product_methods(self) -> frozenset[str]:
        """The name of each method a product class has."""
        if self._product_methods is None:
            trees = [m.tree for name, m in self.hierarchy.index.items() if not rename_reach.is_judged(name)]
            classes = (n for tree in trees for n in ast.walk(tree) if isinstance(n, ast.ClassDef))
            self._product_methods = frozenset(m.name for c in classes for m in c.body if isinstance(m, FUNCTIONS))
        return self._product_methods

    def is_product_function(self, module: str, value: ast.expr) -> bool:
        """Whether a value names a def or a class of product code."""
        named = self.hierarchy.denoted(module, value, self.references(module).get(value))
        product = [n for n in named if isinstance(n, rename_scopes.Binding) and not rename_reach.is_judged(n.module)]
        return any(self.object_functions(n) or self.hierarchy.is_class(n) for n in product)

    def bound_values(self, cls: ast.ClassDef) -> list[tuple[ast.stmt, ast.expr]]:
        """What a class body binds that takes an instance of the class, or the class, as its first argument if it is a
        function, with its statement: `get = Box.get`, `n = property(get)`, and not what it makes static."""
        static = rename_scopes.made_by(cls, "staticmethod")
        found: list[tuple[ast.stmt, ast.expr]] = []
        for statement in (s for s in cls.body if isinstance(s, (ast.Assign, ast.AnnAssign)) and s.value is not None):
            values = statement.value.args if isinstance(statement.value, ast.Call) else [statement.value]
            found += [(statement, value) for value in values if not any(value is one for one in static)]
        return found

    def class_methods(self, cls: str) -> list[Function]:
        """The functions that hold a class under their first parameter, the one at a key: its class methods, each made
        by the decorator, by a call or by its name."""
        module = cls.partition(":")[0]
        found: list[Function] = []
        for node in (n for n in self.nodes(cls) if isinstance(n, ast.ClassDef)):
            for member in (m for m in node.body if isinstance(m, FUNCTIONS)):
                made = any(isinstance(d, ast.Name) and d.id == "classmethod" for d in member.decorator_list)
                if made or member.name in ("__new__", "__init_subclass__", "__class_getitem__"):
                    found.append(member)
            for given in rename_scopes.made_by(node, "classmethod"):
                found += self.functions(module, given)
        return found

    def names_read(
        self, key: str, node: ast.AST, holding: Collection[Function], held: Collection[str] = ()
    ) -> dict[str, Read]:
        """Each name a node of the object at key may read on an object whose class the proof does not follow, with its
        first read: an attribute's, a class pattern's, one that a text spells where it is looked up (`getattr(self,
        "verify")`, `"{0.want}".format(self)`), and ANY_NAME for a name that is made as it runs and for a read of every
        name an object has (ANY_IN_PRODUCT in product code). In test code an object's class as a value is one too:
        called with a test's name, `type(self)(name)`, it makes the case that runs that test. holding are the functions
        whose first parameter is the class, held the names that may hold a test here."""
        module = key.partition(":")[0]
        is_test = rename_reach.is_judged(module)
        looked_at = _looked_at(node) if is_test else set()
        any_name = ANY_NAME if is_test else ANY_IN_PRODUCT
        hands_out = HANDS_OUT if is_test else {"__dict__"}
        classes = {first_parameter(n) for n in ast.walk(node) if n in holding} - {""}
        found: dict[str, Read] = {}

        def is_open(value: ast.expr) -> bool:
            return not is_test or not self.is_apart(module, node, value, frozenset(held))

        # unittest calls a cleanup with what it is given after it: getattr's family looks one name up on it, no class
        cleanups = {id(c): c.args[1:] for c in ast.walk(node) if is_test and self._is_attribute_cleanup(module, c)}
        looked_at.update(id(arguments[0]) for arguments in cleanups.values())
        for inner in ast.walk(node):
            names: list[str] = []
            does, on = MAKES, None  # the text of the look-up, and the object it is done on
            match inner:
                case ast.Attribute(value=value, attr=attr):
                    is_kept = attr in ("__class__", "__init__") and id(inner) in looked_at
                    names = [any_name if attr in hands_out and not is_kept and is_open(value) else attr]
                    does, on = TAKES if attr != "__dict__" else MAKES, value
                case ast.MatchClass(kwd_attrs=attributes):
                    names = attributes
                case ast.Constant(value=str() as text):
                    names = [name for field in _FIELD.findall(text) for name in _ATTRIBUTE.findall(field)]
                case ast.Call(func=ast.Name(id="vars" | "dir"), args=arguments):
                    names = [any_name] if not arguments or is_open(arguments[0]) else []
                    on = arguments[0] if arguments else None
                case ast.Call(func=ast.Attribute(attr=attr)) if id(inner) in cleanups:
                    arguments = cleanups[id(inner)]
                    spelled = str(arguments[1].value) if isinstance(arguments[1], ast.Constant) else any_name
                    names = [any_name if spelled in hands_out else spelled] if is_open(arguments[0]) else []
                    on = arguments[0]
                case ast.Call(func=ast.Name(id="getattr" | "hasattr" | "setattr" | "delattr"), args=arguments):
                    spelled = any_name
                    if len(arguments) > 1 and isinstance(arguments[1], ast.Constant):
                        spelled = str(arguments[1].value)
                    is_test_read = len(arguments) < 2 or is_open(arguments[0])  # fewer where a star fills them
                    names = [any_name if spelled in hands_out else spelled] if is_test_read else []
                    on = arguments[0] if arguments else None
                case ast.Call(func=ast.Name(id="type"), args=[value]) if is_test and id(inner) not in looked_at:
                    names, does, on = [any_name] if is_open(value) else [], TAKES, value
                case ast.Name(id=name, ctx=ast.Load()) if is_test and id(inner) not in looked_at:
                    names, does, on = [any_name] if name in ("type", "__class__", *classes) else [], GIVES, inner
            for name in (n for n in names if n not in found):
                line = getattr(inner, "lineno", getattr(node, "lineno", 1))
                is_any = name in (ANY_NAME, ANY_IN_PRODUCT)  # a spelled name's read says nothing, and quotes nothing
                said = does.format(on=UNSEEN if on is None else ast.unparse(on)) if is_any else ""
                found[name] = Read(key, line, said)
        return found
