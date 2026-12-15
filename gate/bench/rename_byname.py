"""Which names of a module other code may read by their spelling, where no statement of the module shows it: through
another module's import, an attribute of the module, a string that getattr, mock.patch or importlib takes, or unittest's
own lookups. A move or a body change that leaves the module without such a name would break that reader, or make it skip
what it checks."""

import ast
import dataclasses
import functools
import re

from gate.bench import rename_scopes


def is_harness_name(name: str) -> bool:
    """Whether a name, bound in a test module, changes how Python or unittest reads the module: load_tests, a setUp or
    tearDown name, or any dunder name. unittest looks setUpModule, tearDownModule and load_tests up with getattr and
    walks dir(module), so the module's own __getattr__ and __dir__ answer for them."""
    return name == "load_tests" or name.startswith(("setUp", "tearDown")) or (name[:2] == name[-2:] == "__")


def from_source(importer: rename_scopes.PyModule, node: ast.ImportFrom) -> str:
    """The module a from-import reads, a relative one resolved against the importer's package."""
    if not node.level:
        return node.module or ""
    package = importer.module if importer.path.endswith("/__init__.py") else importer.module.rpartition(".")[0]
    for _ in range(node.level - 1):
        package = package.rpartition(".")[0]
    return f"{package}.{node.module}" if node.module else package


# A string that is a name or a dotted path: what getattr, mock.patch, importlib and pkgutil.resolve_name (":" before
# the object) take. A "." at either end joins it to another string. A word of a message is no such string.
DOTTED = re.compile(r"\.?[A-Za-z_]\w*(?:[.:][A-Za-z_]\w*)*\.?")


@dataclasses.dataclass(frozen=True)
class Spelled:
    """What one module's code spells of other modules: the modules its imports name, the names it imports from each, the
    local name of each module or object, the attributes it reads of a repository module, those it reads of a value that
    may be one, and each string that is a dotted path, as its parts ("" before a leading ".")."""

    imports: frozenset[str]
    names: frozenset[tuple[str, str]]  # (module, name) of each from-import, "*" included
    local: frozenset[tuple[str, str]]  # (local name, the dotted name it stands for)
    attributes: frozenset[tuple[str, str]]  # (repository module, attribute)
    loose: frozenset[str]
    paths: frozenset[tuple[str, ...]]
    own_namespace: bool  # it reads its own names in a way no spelling shows: globals(), vars(), sys.modules


def spelled_by(index: dict[str, rename_scopes.PyModule], module: str) -> Spelled:
    """What a module of index spells. An attribute of a name an import from outside the repository binds, or of self or
    cls, is an attribute of something else, so it is left out; one of any other value may be a repository module's."""
    tree = index[module].tree
    names: set[tuple[str, str]] = set()
    local: dict[str, set[str]] = {}
    imports: set[str] = set()
    for node in ast.walk(tree):
        if isinstance(node, ast.ImportFrom):
            source = from_source(index[module], node)
            for alias in node.names:
                names.add((source, alias.name))
                imports |= {source, f"{source}.{alias.name}"}
                local.setdefault(alias.asname or alias.name, set()).add(f"{source}.{alias.name}")
        elif isinstance(node, ast.Import):
            for alias in node.names:
                imports.add(alias.name)
                bound = alias.asname or alias.name.partition(".")[0]
                local.setdefault(bound, set()).add(alias.name if alias.asname else bound)

    def stands_for(value: ast.expr) -> set[str]:
        if isinstance(value, ast.Name):
            return local.get(value.id, set())
        if isinstance(value, ast.Attribute):
            return {f"{base}.{value.attr}" for base in stands_for(value.value)}
        return set()

    attributes: set[tuple[str, str]] = set()
    loose: set[str] = set()
    paths: set[tuple[str, ...]] = set()
    own_namespace = False
    for node in ast.walk(tree):
        match node:
            case ast.Attribute(value=value, attr=attr):
                bases = stands_for(value)
                attributes |= {(base, attr) for base in bases if base in index}
                of_the_repository = any(
                    base not in index and rename_scopes.is_repo_module(index, base.partition(".")[0]) for base in bases
                )
                instance = isinstance(value, ast.Name) and value.id in ("self", "cls")
                if of_the_repository or not (bases or instance):
                    loose.add(attr)
            case ast.Constant(value=str(text)) if DOTTED.fullmatch(text):
                parts = re.split(r"[.:]", text.removesuffix("."))
                paths.add(tuple(parts))
            case ast.Call(func=ast.Name(id=function) | ast.Attribute(attr=function), keywords=keywords):
                own_namespace |= isinstance(node.func, ast.Name) and function in ("globals", "vars")
                if function == "multiple":  # mock.patch.multiple(target, NAME=value)
                    loose |= {keyword.arg for keyword in keywords if keyword.arg}
        if isinstance(node, (ast.Subscript, ast.Attribute)) and ast.unparse(node).startswith("sys.modules"):
            own_namespace = True
    pairs = frozenset((name, target) for name, targets in local.items() for target in targets)
    return Spelled(
        frozenset(imports),
        frozenset(names),
        pairs,
        frozenset(attributes),
        frozenset(loose),
        frozenset(paths),
        own_namespace,
    )


class Written:
    """One side's modules as their authors wrote them (the forms rewrite a side's own trees), and what each spells."""

    def __init__(self, index: dict[str, rename_scopes.PyModule]) -> None:
        self.index = index

    @functools.cached_property
    def spelled(self) -> dict[str, Spelled]:
        return {module: spelled_by(self.index, module) for module in sorted(self.index)}

    def readers(self, module: str) -> tuple[frozenset[str], frozenset[str]]:
        """The modules whose code may hold a module as an object, and the names they know it by. A module holds it that
        imports it, reads it as an attribute, or spells it in a dotted string (for importlib or mock.patch), and may
        hand it to whatever it imports, and that to what it imports. The module itself counts only when it imports
        itself."""
        last = module.rpartition(".")[2]
        known = {last}
        holders: set[str] = set()
        for other, spelled in self.spelled.items():
            local = {name for name, target in spelled.local if target == module}
            known |= local
            named = {path for path in spelled.paths if path[-1] == last and ".".join(path) not in self.index}
            spells = bool(named) or tuple(module.split(".")) in spelled.paths
            reads = last in spelled.loose or (module.rpartition(".")[0], last) in spelled.attributes
            if local or module in spelled.imports or (other != module and (spells or reads)):
                holders.add(other)
        found, pending = set(holders), sorted(holders)
        while pending:
            more = (self.spelled[pending.pop()].imports & self.index.keys()) - found
            found |= more
            pending += sorted(more)
        return frozenset(found - ({module} - holders)), frozenset(known)


@dataclasses.dataclass(frozen=True)
class Unseen:
    """The reads of a module's names at a side that its own statements do not show."""

    written: Written
    module: str
    readers: frozenset[str]  # the modules that may hold it
    known: frozenset[str]  # the names they know it by

    def imported(self, name: str) -> bool:
        """Whether another module imports the name from the module, or * from it."""
        return any({(self.module, name), (self.module, "*")} & s.names for s in self.written.spelled.values())

    def reader(self, name: str, *, below: bool = True) -> str:
        """The first module whose code may read the name by its spelling, "" when none may: an attribute of the module,
        or of a value that may be it in a module that may hold it; in such a module or the module itself, a string that
        is the name or a dotted path ending in it; in any module, a dotted path that names it under the module (with
        below, one that goes on past the name too, as a mock.patch target does)."""
        for other, spelled in self.written.spelled.items():
            holds = other in self.readers
            if (self.module, name) in spelled.attributes or (holds and name in spelled.loose):
                return other
            known = self.known | {""} if holds else self.known
            for path in spelled.paths:
                ends = range(1, len(path)) if below else range(max(len(path) - 1, 1), len(path))
                if (path[-1] == name and (holds or other == self.module)) or any(
                    path[k] == name and path[k - 1] in known for k in ends
                ):
                    return other
        return ""

    def __call__(self, name: str) -> bool:
        """Whether the name may be read at all so: by unittest, imported, looked up, or read in the module's own
        namespace."""
        own = self.written.spelled.get(self.module)
        return (
            is_harness_name(name)
            or (own is not None and own.own_namespace)
            or self.imported(name)
            or bool(self.reader(name))
        )


def read_unseen(written: Written, module: str) -> Unseen:
    return Unseen(written, module, *written.readers(module))
