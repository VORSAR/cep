"""What test code may find when it looks a member up without naming its class: a name it spells (`case.expected()`,
`getattr(case, "expected")`), or any name at all, when it makes the name as it runs (`getattr(case, name)`), takes the
class of an object, or hands the object to product code. Only an object that may be a test leads to a test: a module, an
instance of a fixture class and what product code gives are none, whatever their names are."""

import ast
import dataclasses
import re
import types
from collections.abc import Callable, Collection, Container, Iterator, Mapping

from gate.bench import rename_brings, rename_reach, rename_scopes

FUNCTIONS = (ast.FunctionDef, ast.AsyncFunctionDef)
type Function = ast.FunctionDef | ast.AsyncFunctionDef | ast.Lambda
# No member has either name, so no string in the source can be taken for one: a name that test code makes, and one that
# product code does, which holds a test's instance only when a test hands it over.
ANY_NAME, ANY_IN_PRODUCT = "", "*"
_WORD = re.compile(r"\w+")

# What gives the class of an object, or every name it has, and what a case of unittest runs: whoever reads one may run
# any test of the class.
HANDS_OUT = frozenset(
    {"__class__", "__dict__", "__init__", "__self__", "__self_class__", "__thisclass__", "_testMethodName"}
)
ABOVE = frozenset({"__base__", "__bases__", "__mro__", "mro"})  # read on a class, each gives classes
TAKES_A_CLASS = frozenset({"assertEqual", "assertIn", "assertIs", "assertIsInstance", "assertIsNot", "assertNotEqual"})

MAKES = "looks up a name it makes on what may be a test"
TAKES = "takes the class of what may be a test"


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


def _given(target: ast.expr, value: ast.expr | None) -> Iterator[tuple[ast.expr, ast.expr | None]]:
    """Each part of an assignment's target with the expression it takes; None where that is not one expression."""
    match target, value:
        case ((ast.Tuple(elts=targets) | ast.List(elts=targets)), (ast.Tuple(elts=values) | ast.List(elts=values))) if (
            len(targets) == len(values) and not any(isinstance(e, ast.Starred) for e in (*targets, *values))
        ):
            for part, item in zip(targets, values, strict=True):
                yield from _given(part, item)
        case ((ast.Tuple(elts=targets) | ast.List(elts=targets)), _):
            for part in targets:
                yield from _given(part, None)
        case ast.Starred(value=part), _:
            yield from _given(part, None)
        case _:
            yield target, value


def _local_values(node: ast.AST) -> dict[str, list[ast.expr | None]]:
    """Each name a function of a node binds, or one inside it, with every value it takes there; None stands for what is
    not followed: a caller's argument, a loop's item, what a `with` gives."""
    found: dict[str, list[ast.expr | None]] = {}
    assigned: set[int] = set()
    for inner in ast.walk(node):
        pairs: list[tuple[ast.expr, ast.expr | None]] = []
        match inner:
            case ast.Assign(targets=targets, value=value):
                pairs = [pair for target in targets for pair in _given(target, value)]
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
        self._values: dict[int, dict[str, list[ast.expr | None]]] = {}  # a node, by id -> _local_values

    def is_apart(self, module: str, node: ast.AST, value: ast.expr, seen: frozenset[str] = frozenset()) -> bool:
        """Whether an expression in a node is known to give an object that is no test and no test's class: a module, a
        class no test derives from, an instance of one, what product code defines or gives, a literal, or a name that
        takes only such values. What product code was given a test may give it back; that use is counted where the test
        is handed over."""
        match value:
            case ast.Constant() | ast.JoinedStr() | ast.Tuple() | ast.List() | ast.Set() | ast.Dict():
                return True
            case ast.IfExp(body=first, orelse=second):
                return all(self.is_apart(module, node, part, seen) for part in (first, second))
            case ast.BoolOp(values=parts):
                return all(self.is_apart(module, node, part, seen) for part in parts)
            case ast.Call(func=func):
                return self._makes_what_is_apart(module, func)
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
            receiver = self.hierarchy.receiver_class(reference)
            if receiver is not None and self._values_of(node).get(value.id) == [None]:
                return self._is_fixture(receiver)
            values = self._values_of(node).get(value.id, [None])
            return value.id not in seen and all(
                v is not None and self.is_apart(module, node, v, seen | {value.id}) for v in values
            )
        outside = self.brings.named_outside(module, value)
        return outside is not None and isinstance(outside[0], types.ModuleType)

    def _values_of(self, node: ast.AST) -> dict[str, list[ast.expr | None]]:
        if id(node) not in self._values:
            self._values[id(node)] = _local_values(node)
        return self._values[id(node)]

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

    def functions(self, module: str, value: ast.expr) -> list[Function]:
        """The defs and lambdas a value names or is."""
        if isinstance(value, ast.Lambda):
            return [value]
        named = self.hierarchy.denoted(module, value, self.references(module).get(value))
        objects = [n for n in named if isinstance(n, rename_scopes.Binding) and n.holder < 0]
        found = [node for n in objects for node in self.nodes(f"{n.module}:{'.'.join((*n.scope, n.name))}")]
        return [node for node in found if isinstance(node, FUNCTIONS)]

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

    def names_read(self, key: str, node: ast.AST, holding: Collection[Function]) -> dict[str, Read]:
        """Each name a node of the object at key may read on an object whose class the proof does not follow, with its
        first read: an attribute's, a class pattern's, one that a string spells (`getattr(self, "verify")`,
        `"{0.want}".format(self)`), and ANY_NAME for a name that is made as it runs and for a read of every name an
        object has (ANY_IN_PRODUCT in product code). In test code an object's class as a value is one too: called with
        a test's name, `type(self)(name)`, it makes the case that runs that test. holding are the functions whose first
        parameter is the class."""
        module = key.partition(":")[0]
        is_test = rename_reach.is_judged(module)
        looked_at = _looked_at(node) if is_test else set()
        any_name = ANY_NAME if is_test else ANY_IN_PRODUCT
        hands_out = HANDS_OUT if is_test else {"__dict__"}
        classes = {first_parameter(n) for n in ast.walk(node) if n in holding} - {""}
        found: dict[str, Read] = {}

        def is_open(value: ast.expr) -> bool:
            return not is_test or not self.is_apart(module, node, value)

        for inner in ast.walk(node):
            names: list[str] = []
            does = MAKES
            match inner:
                case ast.Attribute(value=value, attr=attr):
                    is_kept = attr in ("__class__", "__init__") and id(inner) in looked_at
                    names = [any_name if attr in hands_out and not is_kept and is_open(value) else attr]
                    does = TAKES if attr != "__dict__" else MAKES
                case ast.MatchClass(kwd_attrs=attributes):
                    names = attributes
                case ast.Constant(value=str() as text):
                    names = _WORD.findall(text) if "{" in text else [text] if text.isidentifier() else []
                case ast.Call(func=ast.Name(id="vars" | "dir"), args=arguments):
                    names = [any_name] if not arguments or is_open(arguments[0]) else []
                case ast.Call(func=ast.Name(id="getattr" | "hasattr" | "setattr"), args=[value, name, *_]):
                    is_spelled = isinstance(name, ast.Constant) and name.value not in hands_out
                    names = [any_name] if not is_spelled and is_open(value) else []
                case ast.Call(func=ast.Name(id="type"), args=[value]) if is_test and id(inner) not in looked_at:
                    names, does = [any_name] if is_open(value) else [], TAKES
                case ast.Name(id=name, ctx=ast.Load()) if is_test and id(inner) not in looked_at:
                    names, does = [any_name] if name in ("type", "__class__", *classes) else [], TAKES
            for name in names:
                line = getattr(inner, "lineno", getattr(node, "lineno", 1))
                found.setdefault(name, Read(key, line, does if name in (ANY_NAME, ANY_IN_PRODUCT) else ""))
        return found
