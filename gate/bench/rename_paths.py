"""The path rule of a schema-2 move across directories: a module that builds a path from its own location reads the
same text at a new depth and names another directory, so every path expression of a moved module (and of a module
that reads a moved module's __file__) is evaluated to the repository path it names at each side, the before side's
passed through the map's files moves. A target is repo-relative and normalised: "" is the repository root, and a
path above it is written "../<rest>"."""

import ast
import dataclasses
import posixpath
from collections.abc import Mapping

from gate.bench import rename_map, rename_scopes

FORM_REFUSAL = (
    "{module}:{line}: __file__ is used in a form the proof does not evaluate; a move across directories needs the "
    "plant proof"
)
REBOUND_REFUSAL = (
    "{module}:{line}: {name} holds a path and is bound more than once; the proof cannot tell which value a read sees"
)
ABSOLUTE_REFUSAL = "{module}:{line}: an absolute path in a path expression"
SOURCE_REFUSAL = (
    "{module}:{line}: {source} is a location the proof does not evaluate; a move across directories needs the plant "
    "proof"
)
# The other ways a module reads where it or another module lies.
LOCATION_NAMES = frozenset({"__spec__", "__loader__", "__path__"})
LOCATION_CALLS = frozenset(
    {"inspect.getfile", "inspect.getsourcefile", "inspect.getabsfile", "importlib.resources.files"}
)

# The calls whose one argument's value is their value, by the callee's dotted text.
WRAPPERS = frozenset(
    {"os.path.abspath", "os.path.realpath", "os.path.normpath", "os.fspath", "str", "pathlib.Path", "Path"}
)
# The methods of a path whose value is the path's own.
SAME_METHODS = frozenset({"resolve", "absolute"})


@dataclasses.dataclass(frozen=True)
class PathUse:
    module: str  # dotted module
    line: int
    col: int
    target: str  # repo-relative, normalised; "../x" above the root


def _normal(path: str) -> str:
    """A repo-relative path normalised, "" for the root."""
    normal = posixpath.normpath(path or ".")
    return "" if normal == "." else normal


def _parent(path: str) -> str:
    return _normal(posixpath.join(path or ".", ".."))


def _dotted(node: ast.expr) -> str:
    """The dotted text of a name or an attribute chain on one; "" for any other expression."""
    if isinstance(node, ast.Name):
        return node.id
    if isinstance(node, ast.Attribute):
        head = _dotted(node.value)
        return f"{head}.{node.attr}" if head else ""
    return ""


@dataclasses.dataclass
class _Evaluation:
    """One evaluation's inputs and the absolute-path constants it met (each a node the refusal names)."""

    here: str
    names: Mapping[str, str]
    side_paths: Mapping[str, str]
    absolute: list[ast.expr] = dataclasses.field(default_factory=list)

    def value(self, node: ast.expr) -> str | None:
        """The target node names, or None when it is not a path expression."""
        match node:
            case ast.Name(id="__file__"):
                return self.here
            case ast.Name(id=name) if name in self.names:
                return self.names[name]
            case ast.Attribute(value=inner, attr="__file__"):
                return self.side_paths.get(_dotted(inner))
            case ast.Attribute(value=inner, attr="parent"):
                return self._then(inner, _parent)
            case ast.Subscript(value=ast.Attribute(value=inner, attr="parents"), slice=ast.Constant(value=k)):
                if isinstance(k, int) and not isinstance(k, bool) and k >= 0:
                    return self._then(inner, lambda path: _normal(posixpath.join(path or ".", *[".."] * (k + 1))))
                return None
            case ast.BinOp(left=inner, op=ast.Div(), right=part):
                return self._joined(inner, [part])
            case ast.Call():
                return self._call(node)
        return None

    def _then(self, node: ast.expr, step) -> str | None:
        inner = self.value(node)
        return None if inner is None else step(inner)

    def _joined(self, node: ast.expr, parts: list[ast.expr]) -> str | None:
        """node joined with string constants; an absolute one is recorded and the whole is no path expression."""
        texts = []
        for part in parts:
            if not (isinstance(part, ast.Constant) and isinstance(part.value, str)):
                return None
            if part.value.startswith("/"):
                self.absolute.append(part)
                return None
            texts.append(part.value)
        return self._then(node, lambda path: _normal(posixpath.join(path or ".", *texts)))

    def _call(self, node: ast.Call) -> str | None:
        if node.keywords:
            return None
        callee = _dotted(node.func)
        if callee in WRAPPERS and len(node.args) == 1:
            return self.value(node.args[0])
        if callee == "os.path.dirname" and len(node.args) == 1:
            return self._then(node.args[0], _parent)
        if callee == "os.path.join" and node.args:
            return self._joined(node.args[0], node.args[1:])
        if isinstance(node.func, ast.Attribute):
            if node.func.attr in SAME_METHODS and not node.args:
                return self.value(node.func.value)
            if node.func.attr == "joinpath":
                return self._joined(node.func.value, node.args)
        return None


def evaluate(node: ast.expr, here: str, names: Mapping[str, str], side_paths: Mapping[str, str]) -> str | None:
    """The repository path node names (the design note's §3.2 forms), or None when it is not a path expression:
    here is the module's repo-relative path, names the path names in scope, side_paths a dotted module (or the dotted
    text an import binds to it) → its path at this side."""
    return _Evaluation(here, names, side_paths).value(node)


# The scopes: a path name is bound exactly once in its scope, outside a loop, to a path expression.

_SCOPE_NODES = (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef, ast.Lambda)
_LOOP_NODES = (ast.For, ast.AsyncFor, ast.While)


def _scope_body(scope: ast.AST) -> list[ast.AST]:
    """The nodes of a scope, nested scopes' own bodies left out (their decorators, defaults and bases kept)."""
    found: list[ast.AST] = []
    stack = list(ast.iter_child_nodes(scope))
    while stack:
        node = stack.pop()
        found.append(node)
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            stack += [*node.decorator_list, *node.args.defaults, *node.args.kw_defaults]
        elif isinstance(node, ast.ClassDef):
            stack += [*node.decorator_list, *node.bases, *(k.value for k in node.keywords)]
        elif isinstance(node, ast.Lambda):
            stack += node.args.defaults
        else:
            stack += ast.iter_child_nodes(node)
    return found


def _bound_names(node: ast.AST) -> list[str]:
    """The names one statement or expression node binds."""
    match node:
        case ast.Name(ctx=ast.Store() | ast.Del(), id=name):
            return [name]
        case ast.alias(name=name, asname=asname):
            return [asname or name.partition(".")[0]]
        case ast.FunctionDef(name=name) | ast.AsyncFunctionDef(name=name) | ast.ClassDef(name=name):
            return [name]
        case ast.ExceptHandler(name=str() as name):
            return [name]
    return []


def _in_loop(scope: ast.AST, target: ast.AST) -> bool:
    """Whether target lies inside a loop of scope (nested scopes left out)."""
    for node in _scope_body(scope):
        if isinstance(node, _LOOP_NODES) and any(inner is target for inner in ast.walk(node)):
            return True
    return False


def _global_bindings(tree: ast.Module) -> dict[str, int]:
    """Each name a function declares global and binds: how many such bindings it has."""
    counts: dict[str, int] = {}
    for scope in ast.walk(tree):
        if not isinstance(scope, (ast.FunctionDef, ast.AsyncFunctionDef)):
            continue
        body = _scope_body(scope)
        declared = {name for node in body if isinstance(node, ast.Global) for name in node.names}
        for node in body:
            for name in _bound_names(node):
                if name in declared:
                    counts[name] = counts.get(name, 0) + 1
    return counts


@dataclasses.dataclass
class _ModuleWalk:
    module: rename_scopes.PyModule
    here: str
    side_paths: Mapping[str, str]
    uses: list[PathUse] = dataclasses.field(default_factory=list)
    refused: list[tuple[int, str]] = dataclasses.field(default_factory=list)
    parents: dict[int, ast.AST] = dataclasses.field(default_factory=dict)
    rebound: set[str] = dataclasses.field(default_factory=set)

    def run(self) -> None:
        tree = self.module.tree
        self.side_paths = {**self.side_paths, **import_bindings(tree, self.side_paths)}
        self.parents = {id(child): node for node in ast.walk(tree) for child in ast.iter_child_nodes(node)}
        file_rebound = any("__file__" in _bound_names(node) for node in ast.walk(tree))
        self._scope(tree, {}, _global_bindings(tree), file_rebound)

    def _scope(self, scope: ast.AST, outer: Mapping[str, str], extra: Mapping[str, int], file_rebound: bool) -> None:
        body = _scope_body(scope)
        counts: dict[str, int] = dict(extra)
        for node in body:
            for name in _bound_names(node):
                counts[name] = counts.get(name, 0) + 1
        for node in body:
            if isinstance(node, ast.AugAssign) and isinstance(node.target, ast.Name):
                counts[node.target.id] = counts.get(node.target.id, 0) + 1
        names = {name: target for name, target in outer.items() if name not in counts}
        for node in sorted((n for n in body if isinstance(n, ast.stmt)), key=lambda n: (n.lineno, n.col_offset)):
            if isinstance(node, (ast.Assign, ast.AnnAssign)) and node.value is not None:
                self._binding(scope, node, names, counts)
        self._expressions(body, names, file_rebound)
        for node in body:
            if isinstance(node, _SCOPE_NODES):
                # a class body's names are not visible inside the scopes it holds
                self._scope(node, outer if isinstance(scope, ast.ClassDef) else names, {}, file_rebound)

    def _binding(self, scope: ast.AST, node: ast.Assign | ast.AnnAssign, names: dict[str, str], counts) -> None:
        targets = node.targets if isinstance(node, ast.Assign) else [node.target]
        if len(targets) != 1 or not isinstance(targets[0], ast.Name):
            return
        name = targets[0].id
        target = evaluate(node.value, self.here, names, self.side_paths)
        if target is None:
            return
        if counts.get(name, 0) > 1:
            if name not in self.rebound:
                self.rebound.add(name)
                line = node.lineno
                self.refused.append((line, REBOUND_REFUSAL.format(module=self.module.module, line=line, name=name)))
            return
        if not _in_loop(scope, node):
            names[name] = target

    def _expressions(self, body: list[ast.AST], names: Mapping[str, str], file_rebound: bool) -> None:
        """Every maximal path expression of the scope a use; a __file__ read that is neither a binding's whole value
        nor the operand of an evaluated form, refused."""
        covered: set[int] = set()
        absolute: set[int] = set()
        for node in sorted((n for n in body if isinstance(n, ast.expr)), key=_position):
            if id(node) in covered:
                continue
            evaluation = _Evaluation(self.here, names, self.side_paths)
            target = evaluation.value(node)
            if evaluation.absolute:
                covered.update(id(inner) for inner in ast.walk(node))
                absolute.update(id(inner) for inner in ast.walk(node))
                line = evaluation.absolute[0].lineno
                self.refused.append((line, ABSOLUTE_REFUSAL.format(module=self.module.module, line=line)))
                continue
            if target is None or (isinstance(node, ast.Name) and isinstance(node.ctx, ast.Store)):
                continue
            covered.update(id(inner) for inner in ast.walk(node))
            self.uses.append(PathUse(self.module.module, node.lineno, node.col_offset, target))
        for node in body:
            if source := self._location_source(node):
                line = getattr(node, "lineno", 0)
                self.refused.append((line, SOURCE_REFUSAL.format(module=self.module.module, line=line, source=source)))
                continue
            if id(node) in absolute or not self._is_file_read(node, file_rebound):
                continue
            parent = self.parents.get(id(node))
            if isinstance(parent, (ast.Assign, ast.AnnAssign)) and parent.value is node:
                continue
            if (
                isinstance(parent, ast.expr)
                and _Evaluation(self.here, names, self.side_paths).value(parent) is not None
            ):
                continue
            self.refused.append((node.lineno, FORM_REFUSAL.format(module=self.module.module, line=node.lineno)))

    def _location_source(self, node: ast.AST) -> str:
        """The location source a node reads other than an evaluated __file__ form, "" when it reads none: the
        module's spec, loader or package path, a module's file through inspect or importlib.resources, and the
        __file__ of a module object the code computes."""
        if isinstance(node, ast.Name) and node.id in LOCATION_NAMES and isinstance(node.ctx, ast.Load):
            return node.id
        if isinstance(node, ast.Attribute) and node.attr in LOCATION_NAMES and _dotted(node.value):
            return f"{_dotted(node.value)}.{node.attr}"
        if isinstance(node, ast.Attribute) and node.attr == "__file__" and not _dotted(node.value):
            return "a computed module's __file__"
        if isinstance(node, ast.Call) and _dotted(node.func) in LOCATION_CALLS:
            return _dotted(node.func)
        return ""

    def _is_file_read(self, node: ast.AST, file_rebound: bool) -> bool:
        if isinstance(node, ast.Name) and node.id == "__file__" and isinstance(node.ctx, ast.Load):
            return not file_rebound
        if isinstance(node, ast.Attribute) and node.attr == "__file__":
            return _dotted(node.value) in self.side_paths
        return False


def import_bindings(tree: ast.Module, side_paths: Mapping[str, str]) -> dict[str, str]:
    """Each name a top-level import binds to a module of side_paths (dotted module → path) → that module's path."""
    found: dict[str, str] = {}
    for node in tree.body:
        if isinstance(node, ast.Import):
            for alias in node.names:
                if alias.asname and alias.name in side_paths:
                    found[alias.asname] = side_paths[alias.name]
        elif isinstance(node, ast.ImportFrom) and node.module and node.level == 0:
            for alias in node.names:
                full = f"{node.module}.{alias.name}"
                if full in side_paths:
                    found[alias.asname or alias.name] = side_paths[full]
    return found


def _position(node: ast.expr) -> tuple[int, int, int, int]:
    """Source order, an enclosing expression before the ones it holds."""
    return (node.lineno, node.col_offset, -(node.end_lineno or 0), -(node.end_col_offset or 0))


def path_uses(
    module: rename_scopes.PyModule, here: str, side_paths: Mapping[str, str]
) -> tuple[list[PathUse], list[str]]:
    """Every maximal path expression of the module and its refusal lines (each "<module>:<line>: …")."""
    walk = _ModuleWalk(module, here, side_paths)
    walk.run()
    uses = sorted(walk.uses, key=lambda use: (use.line, use.col))
    return uses, [line for _, line in sorted(set(walk.refused))]


# The moves the rule applies to, and the modules it reads.


def _moved_pairs(rmap: rename_map.RenameMap) -> list[tuple[str, str, str]]:
    """Each move across directories of a schema-2 map: (its label, before path, after path); a files pair of .py
    modules, then a Python moves entry."""
    if rmap.schema < 2:
        return []
    pairs = []
    for i, entry in enumerate(rmap.files):
        if entry.from_.endswith(".py") and posixpath.dirname(entry.from_) != posixpath.dirname(entry.to):
            pairs.append((f"files[{i}]", entry.from_, entry.to))
    for i, move in enumerate(rmap.moves):
        if rename_map.is_py_module(move.from_) and rename_map.is_py_module(move.to):
            before_path, after_path = (m.replace(".", "/") + ".py" for m in (move.from_, move.to))
            if posixpath.dirname(before_path) != posixpath.dirname(after_path):
                pairs.append((f"moves[{i}]", before_path, after_path))
    return pairs


def _side_paths(index: Mapping[str, rename_scopes.PyModule]) -> dict[str, str]:
    return {name: module.path for name, module in index.items()}


def _readers(index: Mapping[str, rename_scopes.PyModule], moved_path: str) -> list[rename_scopes.PyModule]:
    """Every module of a side that reads <the moved module>.__file__ (through any import binding)."""
    side_paths = _side_paths(index)
    found = []
    for name in sorted(index):
        bound = {**side_paths, **import_bindings(index[name].tree, side_paths)}
        if any(
            isinstance(node, ast.Attribute) and node.attr == "__file__" and bound.get(_dotted(node.value)) == moved_path
            for node in ast.walk(index[name].tree)
        ):
            found.append(index[name])
    return found


def _involved(index: Mapping[str, rename_scopes.PyModule], path: str) -> list[rename_scopes.PyModule]:
    """The moved module at its side's path, then each module reading its __file__."""
    own = [module for module in index.values() if module.path == path]
    return [*own, *(module for module in _readers(index, path) if module.path != path)]


def path_refusals(
    before: dict[str, rename_scopes.PyModule], after: dict[str, rename_scopes.PyModule], rmap: rename_map.RenameMap
) -> list[str]:
    """Each refusal of the path rule, prefixed by the move entry it serves, before side first; each line once."""
    lines: list[str] = []
    for label, before_path, after_path in _moved_pairs(rmap):
        for index, path in ((before, before_path), (after, after_path)):
            side_paths = _side_paths(index)
            for module in _involved(index, path):
                for line in path_uses(module, module.path, side_paths)[1]:
                    if f"{label}: {line}" not in lines:
                        lines.append(f"{label}: {line}")
    return lines


def rebased_targets(
    before: dict[str, rename_scopes.PyModule], after: dict[str, rename_scopes.PyModule], rmap: rename_map.RenameMap
) -> tuple[dict[tuple[str, int, int], str], dict[tuple[str, int, int], str]]:
    """(before side, after side): (module, line, col) → target of every path use in the modules the rule reads, the
    before targets passed through the files moves."""
    moved = {entry.from_: entry.to for entry in rmap.files}
    result: tuple[dict[tuple[str, int, int], str], dict[tuple[str, int, int], str]] = ({}, {})
    for _, before_path, after_path in _moved_pairs(rmap):
        for side, index, path in ((0, before, before_path), (1, after, after_path)):
            side_paths = _side_paths(index)
            for module in _involved(index, path):
                for use in path_uses(module, module.path, side_paths)[0]:
                    target = moved.get(use.target, use.target) if side == 0 else use.target
                    result[side][(use.module, use.line, use.col)] = target
    return result
