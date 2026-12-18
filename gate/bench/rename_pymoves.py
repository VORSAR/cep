"""The Python proof's moves (the design note's §3.3, §3.3a and §3.4): a copy into a support module, a re-point of the
borrowers onto it, a test move between test modules, and a base split with the inherited runs it removes."""

import ast
import collections
import contextlib
import dataclasses
import functools
import unittest
from collections.abc import Callable, Collection, Mapping

from gate.bench import rename_brings, rename_map, rename_ownnames, rename_reach, rename_scopes

# The canonical forms a move compares (renamecheck.object_forms): (index, modules, objects) → each module's top-level
# statements as (label, dump), every reference to an object <module>:<name> of objects keyed as the object it maps to.
Paths = Mapping[tuple[str, int, int], str]  # (module, line, column) of a path expression → the repository path
Forms = Callable[
    [dict[str, rename_scopes.PyModule], list[str], dict[str, str], Paths], dict[str, list[tuple[str, str]]]
]
FirstDifference = Callable[[list[tuple[str, str]], list[tuple[str, str]]], str]
# What every rule module's compare returns: (refused, differ, printed, modules, statements, objects).
Result = tuple[list[str], list[str], list[str], int, int, int]


def bound_names(statement: ast.stmt) -> frozenset[str]:
    """The module-level names a top-level statement binds: a def's or class's name, a plain assignment's names, an
    import's names."""
    match statement:
        case ast.FunctionDef() | ast.AsyncFunctionDef() | ast.ClassDef():
            return frozenset({statement.name})
        case ast.Assign():
            return frozenset(n.id for t in statement.targets for n in ast.walk(t) if isinstance(n, ast.Name))
        case ast.AnnAssign(target=ast.Name(id=name)) | ast.AugAssign(target=ast.Name(id=name)):
            return frozenset({name})
        case ast.Import() | ast.ImportFrom():
            return frozenset((a.asname or a.name).partition(".")[0] for a in statement.names)
    return frozenset()


def _is_docstring(statement: ast.stmt) -> bool:
    return (
        isinstance(statement, ast.Expr)
        and isinstance(statement.value, ast.Constant)
        and isinstance(statement.value.value, str)
    )


@dataclasses.dataclass(frozen=True)
class _Plan:
    """The map's moves read as objects: (from module, name) → to module for what leaves its module (a re-point's, a
    support move's and a test move's decls), and for what is copied (copies); the names each module gains."""

    leaves: dict[tuple[str, str], str]
    copied: dict[tuple[str, str], str]
    gains: dict[str, frozenset[str]]

    def objects(self, *, with_copies: bool) -> dict[str, str]:
        pairs = {**self.leaves, **(self.copied if with_copies else {})}
        return {f"{a}:{x}": f"{to}:{x}" for (a, x), to in sorted(pairs.items())}


def _plan(rmap: rename_map.RenameMap, before: dict[str, rename_scopes.PyModule]) -> _Plan:
    """The plan of a map over the before side's modules: a decls entry's to gains each name it does not declare there,
    a test module's always. A re-point's to declared the copy at the before side, so it holds the name at both sides;
    a support module that gains the name takes it as a test module takes a moved test, compared with the one that
    left by the copy check."""
    leaves: dict[tuple[str, str], str] = {}
    copied: dict[tuple[str, str], str] = {}
    gains: dict[str, set[str]] = {}
    for move in rmap.moves:
        held = _declared(before, move.to)
        for name in move.decls:
            leaves[(move.from_, name)] = move.to
            if rename_map.is_test_module(move.to) or name not in held:
                gains.setdefault(move.to, set()).add(name)
        for copy in move.copies:
            copied[(move.from_, copy.from_.partition(":")[2])] = move.to
            gains.setdefault(move.to, set()).add(copy.to.partition(":")[2])
    return _Plan(leaves, copied, {m: frozenset(n) for m, n in gains.items()})


def _declared(index: dict[str, rename_scopes.PyModule], module: str) -> dict[str, ast.stmt]:
    """Each module-level name a module's top-level statements bind, but by an import, mapped to its statement."""
    if module not in index:
        return {}
    return {
        name: s
        for s in index[module].tree.body
        if not isinstance(s, (ast.Import, ast.ImportFrom))
        for name in sorted(bound_names(s))
    }


def _entry_refusals(
    i: int, move: rename_map.Move, before: dict[str, rename_scopes.PyModule], after: dict[str, rename_scopes.PyModule]
) -> list[str]:
    """An entry's exit-2 refusals: its modules, its names at their two places, and its copies' names."""
    a, to = move.from_, move.to
    test_move = rename_map.is_test_module(to)
    present = (
        a in before and (test_move or a in after) and to in after and (test_move or not move.decls or to in before)
    )
    if not present:
        return [f"moves[{i}]: {a} and {to} are not Python modules of this map's side"]
    refused: list[str] = []
    at_a, at_to = _declared(before, a), _declared(before, to)
    for j, name in enumerate(move.decls):
        if name not in at_a:
            refused.append(f"moves[{i}]: decls[{j}]: {name} is not declared in {a}")
        elif test_move and name in at_to:
            refused.append(f"moves[{i}]: decls[{j}]: {name} is already declared in {to}")
    for j, copy in enumerate(move.copies):
        old, new = copy.from_.partition(":")[2], copy.to.partition(":")[2]
        if old != new:
            refused.append(f"moves[{i}]: copies[{j}]: {copy.from_} copies onto {copy.to}; rename it in place first")
        elif old not in at_a:
            refused.append(f"moves[{i}]: copies[{j}]: {old} is not declared in {a}")
        elif new in at_to:
            refused.append(f"moves[{i}]: {copy.to} exists before the copy; a copy adds a name")
    return refused


def _moved_names(move: rename_map.Move) -> list[str]:
    """The names an entry moves, re-points or copies, in the map's order."""
    return [*move.decls, *(copy.from_.partition(":")[2] for copy in move.copies)]


def _binding_counts(tree: ast.Module) -> collections.Counter[str]:
    """How often an import of a module binds each name: the main block, which does nothing as it loads, left out."""
    body = [statement for statement in tree.body if not rename_reach.does_nothing(statement, ())]
    return rename_brings.binding_counts(ast.Module(body, []))


# What a statement is made of when making its value runs nothing: it only binds names to new or given objects.
RUNS_NOTHING = (
    *(ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef, ast.Assign, ast.AnnAssign, ast.Pass, ast.Expr),
    *(ast.Constant, ast.Name, ast.Attribute, ast.Tuple, ast.List, ast.Dict, ast.Set, ast.Lambda),
    *(ast.keyword, ast.expr_context),
)
# Functions that keep what they are given, the function or class they decorate too, and run none of it.
KEEPERS = (
    *(classmethod, staticmethod, property, functools.cache, functools.lru_cache, functools.partial),
    *(contextlib.contextmanager, contextlib.asynccontextmanager, dataclasses.dataclass, dataclasses.field),
    *(unittest.expectedFailure, unittest.skip, unittest.skipIf, unittest.skipUnless),
)


class _LoadOrder:
    """Which of a module's moved statements need their order: one that reads another as the module loads, through the
    functions it runs too, and two that run code over one value, which either may change. One that runs nothing needs
    only the names it reads itself: a def, a class of defs, a literal."""

    def __init__(self, module: str, index: dict[str, rename_scopes.PyModule], moving: Collection[str]) -> None:
        self.module, self.brings = module, rename_brings.Brings(index)
        declared = _declared(index, module)
        self.reads = {x: rename_ownnames.module_reads(declared[x]) & set(moving) for x in moving}
        self.runs: dict[str, bool] = {}
        self.needs: dict[str, set[str]] = {}
        for name in moving:
            parts = list(rename_ownnames.evaluated(declared[name]))
            self.runs[name] = any(map(self._runs, parts))
            read = {p.id for p in parts if isinstance(p, ast.Name)} & set(moving)
            self.needs[name] = self._reached(name) if self.runs[name] else read

    def _runs(self, part: ast.AST) -> bool:
        """Whether a part of a statement runs a function, by a call, a decorator, a metaclass or an operator."""
        if isinstance(part, ast.Call):
            return not self._keeps(part.func)
        if isinstance(part, ast.ClassDef) and part.keywords:
            return True
        made = (d.func if isinstance(d, ast.Call) else d for d in getattr(part, "decorator_list", ()))
        return not isinstance(part, RUNS_NOTHING) or not all(map(self._keeps, made))

    def _keeps(self, func: ast.expr) -> bool:
        found = self.brings.named_outside(self.module, func)
        return found is not None and any(found[0] is keeper for keeper in KEEPERS)

    def _reached(self, name: str) -> set[str]:
        found: set[str] = set()
        pending = [name]
        while pending:
            new = self.reads[pending.pop()] - found
            found |= new
            pending += new
        return found

    def matters(self, one: str, other: str) -> bool:
        if one in self.needs[other] or other in self.needs[one]:
            return True
        return self.runs[one] and self.runs[other] and not self.needs[one].isdisjoint(self.needs[other])


def _binding_refusals(
    i: int,
    move: rename_map.Move,
    before: dict[str, rename_scopes.PyModule],
    after: dict[str, rename_scopes.PyModule],
    plan: _Plan,
) -> list[str]:
    """The names of an entry that one statement does not show whole. A name is compared by the statement that declares
    it, and a module that binds it again gives its readers the other binding; a statement that binds a second name
    takes that name along; and one that reads or changes another moved name as the module loads needs their order
    (_LoadOrder)."""
    refused: list[str] = []
    for side, module, index in (("before", move.from_, before), ("after", move.to, after)):
        counts = _binding_counts(index[module].tree)
        for name in _moved_names(move):
            if counts[name] > 1:
                refused.append(
                    f"moves[{i}]: {module}:{name} is bound {counts[name]} times {side} the move; the proof compares a "
                    "name its module binds once"
                )
    moving = {x for (m, x) in (*plan.leaves, *plan.copied) if m == move.from_}
    declared = _declared(before, move.from_)
    for name in _moved_names(move):
        along = set(rename_brings.module_bindings(ast.Module([declared[name]], []), comprehensions=False)) - moving
        if along:
            refused.append(
                f"moves[{i}]: the statement that binds {move.from_}:{name} also binds {', '.join(sorted(along))}, "
                "which does not move"
            )
    lines = [
        {name: s.lineno for name, s in _declared(index, m).items()}
        for index, m in ((before, move.from_), (after, move.to))
    ]
    kept = [name for name in _moved_names(move) if name in lines[1]]
    was, now = (sorted(kept, key=lambda name: (at[name], name)) for at in lines)
    order = _LoadOrder(move.from_, before, kept) if was != now else None
    place = {name: k for k, name in enumerate(now)}
    pairs = ((x, y) for k, x in enumerate(was) for y in was[k + 1 :] if place[y] < place[x])
    if order is not None and (swapped := next(((x, y) for x, y in pairs if order.matters(x, y)), None)):
        refused.append(
            f"moves[{i}]: {move.to} declares {swapped[1]} before {swapped[0]}, {move.from_} after it; what a module "
            "makes as it loads depends on the order"
        )
    return refused


def _read_refusals(
    i: int, move: rename_map.Move, before: dict[str, rename_scopes.PyModule], after: dict[str, rename_scopes.PyModule]
) -> list[str]:
    """The names an entry's objects read that their module binds again, deletes, or imports below them. An object is
    compared with each name it reads as what one import gives; a second binding or a del is what the object finds as
    it runs, and a value made above the import reads the builtin. Which reads come first is not followed."""
    refused: list[str] = []
    names = _moved_names(move)
    for side, module, index in (("before", move.from_, before), ("after", move.to, after)):
        tree = index[module].tree
        counts = _binding_counts(tree)
        imported = {
            name: s.lineno for s in tree.body if isinstance(s, (ast.Import, ast.ImportFrom)) for name in bound_names(s)
        }
        declared = _declared(index, module)
        for name in (n for n in names if n in declared):
            for read in sorted(rename_ownnames.module_reads(declared[name]) - set(names)):
                if counts[read] > 1:
                    refused.append(
                        f"moves[{i}]: {module}:{read}, which {name} reads, is bound {counts[read]} times {side} the "
                        "move; the proof compares a name its module binds once"
                    )
                elif imported.get(read, 0) > declared[name].lineno:
                    refused.append(f"moves[{i}]: {module} imports {read} below {name}, which reads it")
    return refused


OPERATORS = (ast.BinOp, ast.UnaryOp, ast.Compare)


def _lost_test_refusals(
    i: int, move: rename_map.Move, before: dict[str, rename_scopes.PyModule], brings: rename_brings.Brings
) -> list[str]:
    """The names a re-point or a copy puts in a support module that may be a class with tests, inherited ones too:
    unittest loads no support module, so the re-point that takes the class from its test module takes its tests. What
    an operator gives is a value while no class of the repository defines an operator, and so is what a function
    declares as one, unless the call reaches a class with a test; any other call, a subscript or a name that does not
    resolve may be a class."""
    if rename_map.is_test_module(move.to):
        return []
    declared = _declared(before, move.from_)
    return [
        f"moves[{i}]: {move.from_}:{name} may hold a test, which unittest does not load from {move.to}"
        for name in _moved_names(move)
        if not brings.name_brings_no_test(move.from_, name)
        and not brings.is_declared_value(move.from_, declared[name])
        and not (isinstance(getattr(declared[name], "value", None), OPERATORS) and brings.operators_give_values())
    ]


def _closure_refusals(
    i: int, move: rename_map.Move, index: dict[str, rename_scopes.PyModule], plan: _Plan
) -> list[str]:
    """A copied or test-moved object of A that refers to an object of A which neither moves nor is copied."""
    a = move.from_
    names = [
        *([] if not rename_map.is_test_module(move.to) else move.decls),
        *(c.from_.partition(":")[2] for c in move.copies),
    ]
    if not names:
        return []
    moving = {x for (m, x) in (*plan.leaves, *plan.copied) if m == a}
    declared = _declared(index, a)
    references = rename_scopes.references(index, a, rename_scopes.Hierarchy(index))
    refused: list[str] = []
    for name in names:
        statement = declared[name]
        seen: set[str] = set()
        for node, reference in sorted(references.items(), key=lambda item: (item[0].lineno, item[0].col_offset)):
            if not (statement.lineno <= node.lineno <= (statement.end_lineno or statement.lineno)):
                continue
            if not isinstance(reference, rename_scopes.Binding) or reference.module != a:
                continue
            top = reference.scope[0] if reference.scope else reference.name
            if top not in moving and top in declared and top not in seen:
                seen.add(top)
                refused.append(
                    f"moves[{i}]: {a}:{name} refers to {a}:{top}, which does not move; add it to decls or copies"
                )
    return refused


def _support_import_refusals(i: int, move: rename_map.Move, after: dict[str, rename_scopes.PyModule]) -> list[str]:
    """A support module (a copy's or a re-point's to) that imports a test module (D8)."""
    if rename_map.is_test_module(move.to) or move.to not in after:
        return []
    imported: list[str] = []
    for node in ast.walk(after[move.to].tree):
        if isinstance(node, ast.ImportFrom) and node.module and not node.level:
            imported += [node.module, *(f"{node.module}.{alias.name}" for alias in node.names)]
        elif isinstance(node, ast.Import):
            imported += [alias.name for alias in node.names]
    tests = sorted({m for m in imported if m in after and rename_map.is_test_module(m)})
    return [f"moves[{i}]: {move.to} imports the test module {m}" for m in tests]


class _AliasReads(ast.NodeTransformer):
    """In the rewritten forms, an attribute of a test or support module's alias written as the object it names. Such a
    module is never a value, and nothing sets a name on it, so `rows.Base` and an imported `Base` are one object. A
    product module's names are patched through the module, so a read of one stays as it is written."""

    def visit_Attribute(self, node: ast.Attribute) -> ast.expr:
        # the forms write a module reference as its dotted name, and an attribute of it as <module>:<object>
        self.generic_visit(node)
        match node:
            case ast.Attribute(value=ast.Name(id=module), attr=attr, ctx=ast.Load()) if (
                ":" in attr and ":" not in module
            ):
                return ast.Name(attr, ast.Load()) if rename_reach.is_judged(module) else node
        return node


@dataclasses.dataclass
class _Side:
    """One side's forms of a set of modules, each statement with the names it binds and its rewritten node."""

    index: dict[str, rename_scopes.PyModule]
    forms: dict[str, list[tuple[str, str]]]
    names: dict[str, list[frozenset[str]]]
    nodes: dict[str, list[ast.stmt]]
    imports: dict[str, list[bool]]
    uses: dict[str, list[frozenset[str]]]  # the names each statement reads from the module, before the rewrite
    brings: rename_brings.Brings  # what its imports bring, read before the rewrite


def _imports_moved(statement: ast.stmt, moved: frozenset[str]) -> bool:
    """Whether a statement is an import of one of the moves' modules (judged by the import clauses, not in order)."""
    if isinstance(statement, ast.ImportFrom) and statement.module and not statement.level:
        return statement.module in moved or any(f"{statement.module}.{a.name}" in moved for a in statement.names)
    return isinstance(statement, ast.Import) and any(a.name in moved for a in statement.names)


def _side(
    texts: dict[str, str],
    modules: list[str],
    objects: dict[str, str],
    forms: Forms,
    moved: frozenset[str],
    paths: Paths,
    brings: rename_brings.Brings,
) -> _Side:
    """The canonical forms of modules (each present in texts), with each statement's bound names read before the
    rewrite: a statement the forms drop (the docstring) is the body's first."""
    index = rename_scopes.index_modules(texts)
    present = sorted(m for m in modules if m in index)
    # the names are read before the forms rewrite every name to its key
    original = {
        m: [(bound_names(s), _imports_moved(s, moved), rename_ownnames.module_reads(s)) for s in index[m].tree.body]
        for m in present
    }
    computed = forms(index, present, objects, paths)
    for m in present:
        index[m].tree.body = [_AliasReads().visit(statement) for statement in index[m].tree.body]
        dumps = (ast.dump(statement, include_attributes=False) for statement in index[m].tree.body)
        computed[m] = [(label, dump) for (label, _), dump in zip(computed[m], dumps, strict=True)]
    names: dict[str, list[frozenset[str]]] = {}
    imports: dict[str, list[bool]] = {}
    uses: dict[str, list[frozenset[str]]] = {}
    for m in present:
        kept = original[m][len(original[m]) - len(computed[m]) :]
        names[m] = [n for n, _, _ in kept]
        imports[m] = [i for _, i, _ in kept]
        uses[m] = [u for _, _, u in kept]
    nodes = {m: list(index[m].tree.body) for m in present}
    return _Side(index, computed, names, nodes, imports, uses, brings)


def _alias_names(side: _Side, module: str, k: int) -> list[str]:
    """The name each alias of the import statement at k binds, in order; [] when the statement is no import or its
    aliases are not the names it binds."""
    node = side.nodes[module][k]
    if not isinstance(node, (ast.Import, ast.ImportFrom)):
        return []
    names = [(alias.asname or alias.name).partition(".")[0] for alias in node.names]
    return names if frozenset(names) == side.names[module][k] else []


def _only_read_by(side: _Side, module: str, k: int, name: str, objects: Collection[str]) -> bool:
    """Whether the name the import at k binds is read, and only by statements that bind nothing but objects."""
    readers = [j for j, read in enumerate(side.uses[module]) if j != k and name in read]
    return bool(readers) and all(
        side.names[module][j] <= frozenset(objects)
        and not isinstance(side.nodes[module][j], (ast.Import, ast.ImportFrom))
        for j in readers
    )


def _arriving_imports(module: str, before: _Side, after: _Side, plan: _Plan) -> dict[int, frozenset[str]]:
    """The imported names a module gains for what arrives in it, by the import statement's position at the after
    side: a copy's objects in a support module, a test move's in a test module. Each is a name the module did not
    hold before that only the arrived objects read, and brings no test."""
    arrived = {x for (_, x), to in plan.copied.items() if to == module}
    if rename_map.is_test_module(module):
        arrived |= {x for (_, x), to in plan.leaves.items() if to == module}
    if not arrived:
        return {}
    held = set().union(*before.names[module])
    found: dict[int, frozenset[str]] = {}
    for k in range(len(after.nodes[module])):
        if after.imports[module][k]:
            continue
        gained = frozenset(
            name
            for name in _alias_names(after, module, k)
            if name not in held
            and _only_read_by(after, module, k, name, arrived)
            and after.brings.name_is_free(module, name)
        )
        if gained:
            found[k] = gained
    return found


def _departing_imports(module: str, before: _Side, after: _Side, leaving: Collection[str]) -> dict[int, frozenset[str]]:
    """The imported names a module drops with what leaves it (a move's objects, or a split class's members but its
    tests), by the import statement's position at the before side: each a name only the statements binding leaving
    names read, that the module neither binds nor reads after, and that takes no test with it. Another module that
    still read it from here would read a name the module no longer binds, which the reach rule refuses before any
    compare."""
    if not leaving:
        return {}
    still = set().union(*after.names[module], *after.uses[module])
    found: dict[int, frozenset[str]] = {}
    for k in range(len(before.nodes[module])):
        if before.imports[module][k]:
            continue
        dropped = frozenset(
            name
            for name in _alias_names(before, module, k)
            if name not in still
            and _only_read_by(before, module, k, name, leaving)
            and before.brings.name_is_free(module, name)
        )
        if dropped:
            found[k] = dropped
    return found


def _import_without(side: _Side, module: str, k: int, names: frozenset[str]) -> tuple[str, str] | None:
    """The form of the import statement at k with the aliases binding names taken out; None when none is left."""
    rest = _dump_without(side.nodes[module][k], names)
    return None if rest is None else (side.forms[module][k][0], rest)


def _dump_without(node: ast.stmt, names: frozenset[str]) -> str | None:
    """The dump of an import statement with the aliases binding names taken out; None when none is left."""
    assert isinstance(node, (ast.Import, ast.ImportFrom))
    aliases = [a for a in node.names if (a.asname or a.name).partition(".")[0] not in names]
    if not aliases:
        return None
    # the node itself dumped with fewer aliases, so every other field an import holds is printed as Python gives it
    every = node.names
    node.names = aliases
    try:
        return ast.dump(node, include_attributes=False)
    finally:
        node.names = every


def _statement_at(side: _Side, module: str, name: str) -> tuple[str, ast.stmt] | None:
    for k, names in enumerate(side.names.get(module, [])):
        if name in names and not isinstance(side.nodes[module][k], (ast.Import, ast.ImportFrom)):
            return side.forms[module][k][1], side.nodes[module][k]
    return None


def _inner_label(old: ast.stmt, new: ast.stmt, name: str) -> str:
    """The first differing statement of two declarations' bodies, labelled as a top-level one is (a def's or class's
    name, else statement <k>); the declaration's name when the bodies agree and the header differs."""
    old_body = getattr(old, "body", None)
    new_body = getattr(new, "body", None)
    if not isinstance(old_body, list) or not isinstance(new_body, list):
        return name
    for k in range(max(len(old_body), len(new_body))):
        o = old_body[k] if k < len(old_body) else None
        n = new_body[k] if k < len(new_body) else None
        if o is None or n is None or ast.dump(o) != ast.dump(n):
            s = n if n is not None else o
            if isinstance(s, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                return s.name.rpartition(":")[2].rpartition(".")[2]
            return f"statement {k + 1}"
    return name


Target = tuple[str, str, str]  # ("object", module, name) or ("module", module, "")


def _import_table(
    index: dict[str, rename_scopes.PyModule], module: str, modules: frozenset[str]
) -> tuple[dict[str, Target], dict[int, set[str]]]:
    """The names a module's top-level imports of the moves' modules bind (local name → what it names), and each such
    import statement's position → its local names."""
    table: dict[str, Target] = {}
    at: dict[int, set[str]] = {}
    for k, statement in enumerate(index[module].tree.body):
        if isinstance(statement, ast.ImportFrom) and statement.module and not statement.level:
            for alias in statement.names:
                full = f"{statement.module}.{alias.name}"
                if full in modules:
                    target: Target = ("module", full, "")
                elif statement.module in modules:
                    target = ("object", statement.module, alias.name)
                else:
                    continue
                table[alias.asname or alias.name] = target
                at.setdefault(k, set()).add(alias.asname or alias.name)
        elif isinstance(statement, ast.Import):
            for alias in statement.names:
                if alias.name in modules and alias.asname:
                    table[alias.asname] = ("module", alias.name, "")
                    at.setdefault(k, set()).add(alias.asname)
    return table, at


def _attributes_of(tree: ast.Module, local: str) -> set[str]:
    return {
        node.attr
        for node in ast.walk(tree)
        if isinstance(node, ast.Attribute) and isinstance(node.value, ast.Name) and node.value.id == local
    }


def _module_switches(
    before: dict[str, rename_scopes.PyModule],
    after: dict[str, rename_scopes.PyModule],
    modules: list[str],
    plan: _Plan,
    moved: frozenset[str],
) -> dict[str, str]:
    """<importer>|<A> → <S> for each module-form import of A whose alias an importer keeps while it imports S instead,
    every name it reads through the alias at the after side a name re-pointed from A to S (read from the unrewritten
    trees)."""
    switches: dict[str, str] = {}
    for module in modules:
        if module not in before or module not in after:
            continue
        old, _ = _import_table(before, module, moved)
        new, _ = _import_table(after, module, moved)
        for local, (kind, source, _) in sorted(old.items()):
            kind_after, target, _ = new.get(local, ("", "", ""))
            if kind != "module" or kind_after != "module" or target == source:
                continue
            uses = _attributes_of(after[module].tree, local)
            if uses and all(plan.leaves.get((source, use)) == target for use in uses):
                switches[f"{module}|{source}"] = target
    return switches


def _leaving_reads(module: str, before: _Side, after: _Side, plan: _Plan, at: Mapping[int, set[str]]) -> set[str]:
    """The names a module's imports of the moves' modules bind (at: each import statement's position → its names) that
    it may drop with what leaves it: each read at the before side, and only by the leaving objects, neither bound nor
    read at the after side, and taking no test with it (the rule _departing_imports applies to every other import)."""
    leaving = {x for (m, x) in plan.leaves if m == module}
    if not leaving:
        return set()
    still = set().union(*after.names[module], *after.uses[module])
    return {
        name
        for k, names in at.items()
        for name in names
        if name not in still
        and _only_read_by(before, module, k, name, leaving)
        and before.brings.name_is_free(module, name)
    }


def _import_differences(
    module: str, before: _Side, after: _Side, plan: _Plan, modules: frozenset[str], switches: dict[str, str]
) -> list[str]:
    """The re-point's import clauses (the design note's §3.1): each name of a decls entry imported from its module may
    be imported from the entry's to instead, a module-form import switched with its alias when every use through it is a
    re-pointed name, the module a name leaves may import it back from its new home, and may drop a name only the
    leaving objects read; anything else differs at the first import statement that does not match."""
    old, old_at = _import_table(before.index, module, modules)
    new, new_at = _import_table(after.index, module, modules)
    expected: dict[str, Target] = {}
    for local, (kind, source, name) in old.items():
        to = plan.leaves.get((source, name)) if kind == "object" else None
        expected[local] = ("object", to, name) if to else (kind, source, name)
    for (source, name), to in plan.leaves.items():
        if source == module and name not in expected and new.get(name) == ("object", to, name):
            expected[name] = ("object", to, name)
    for local, (kind, source, _) in old.items():
        if kind == "module" and new.get(local) == ("module", switches.get(f"{module}|{source}"), ""):
            expected[local] = new[local]
    for local in _leaving_reads(module, before, after, plan, old_at):
        expected.pop(local, None)
    wrong = {local for local in expected.keys() | new.keys() if expected.get(local) != new.get(local)}
    # the tables hold one target a name, so a name bound twice is judged by neither
    was, now = (
        collections.Counter(rename_brings.module_bindings(s.brings.index[module].tree)) for s in (before, after)
    )
    wrong |= {local for local in new if now[local] > max(1, was[local])}
    if not wrong:
        return []
    for k, locals_ in sorted(new_at.items()):
        if locals_ & wrong:
            return [f"{module}: statement {k + 1} differs"]
    for k, locals_ in sorted(old_at.items()):
        if locals_ & wrong:
            return [f"{module}: statement {k + 1} differs"]
    return [f"{module}: statement {max(new_at, default=0) + 1} differs"]


def _module_differences(
    module: str,
    before: _Side,
    after: _Side,
    plan: _Plan,
    still: set[tuple[str, str]],
    first_difference: FirstDifference,
) -> list[str]:
    """One compared module's statements, as in a rename, with the move's exemptions taken out: what leaves it at the
    before side, what it gains at the after side, and every import of the moves' modules (judged by the import
    clauses). A module on one side only is accounted when it holds nothing but the move's objects, imports, its
    docstring, and statements that do nothing as it loads (rename_reach.does_nothing)."""
    leaving = {x for (m, x) in plan.leaves if m == module}
    gains = plan.gains.get(module, frozenset()) | {x for (m, x) in still if m == module}

    def kept(
        side: _Side, exempt: frozenset[str] | set[str], reduced: Mapping[int, frozenset[str]]
    ) -> list[tuple[str, str]]:
        """A side's forms without the move's objects and its modules' imports, each import in reduced without the
        names it gains or drops for them."""
        forms: list[tuple[str, str]] = []
        for k, (form, names, is_import) in enumerate(
            zip(side.forms[module], side.names[module], side.imports[module], strict=True)
        ):
            if (names and names <= exempt) or is_import:
                continue
            rest = _import_without(side, module, k, reduced[k]) if k in reduced else form
            if rest is not None:
                forms.append(rest)
        return forms

    if module not in before.forms or module not in after.forms:
        # a module on one side only may hold any import that brings no test, and what does nothing as it loads
        side, exempt = (after, gains) if module in after.forms else (before, leaving)
        if names := side.brings.bringing(module):
            return [f"{module}: import {name} may bring tests" for name in names]
        borrowed = side.brings.imported(module)
        written = side.brings.index[module].tree.body  # as its author wrote it; the forms rewrite side's own nodes
        nodes = written[len(written) - len(side.nodes[module]) :]
        rest = [
            form
            for form, names, node in zip(side.forms[module], side.names[module], nodes, strict=True)
            if not (names and names <= exempt)
            and not isinstance(node, (ast.Import, ast.ImportFrom))
            and not rename_reach.does_nothing(node, borrowed)
        ]
        return [f"{module}: {rest[0][0]} differs"] if rest else []
    old = kept(before, leaving, _departing_imports(module, before, after, leaving))
    new = kept(after, gains, _arriving_imports(module, before, after, plan))
    difference = first_difference(old, new)
    return [f"{module}: {difference} differs"] if difference else []


def compare_moves(
    before: dict[str, str],
    after: dict[str, str],
    rmap: rename_map.RenameMap,
    changed: frozenset[str],
    *,
    forms: Forms,
    first_difference: FirstDifference,
    paths: tuple[Paths, Paths] = ({}, {}),
) -> Result:
    """The move group's verdict (the design note's §3.3, §3.3a): each entry routed by its form (a test move when its to
    is a test module, else its copies and its re-pointed decls), every other statement of the compared modules compared
    as in a rename. Returns (refused, differ, printed, modules, statements, objects)."""
    before_index, after_index = rename_scopes.index_modules(before), rename_scopes.index_modules(after)
    plan = _plan(rmap, before_index)
    brings = rename_brings.Brings(before_index), rename_brings.Brings(after_index)
    refused: list[str] = []
    for i, move in enumerate(rmap.moves):
        entry = _entry_refusals(i, move, before_index, after_index)
        refused += entry or [
            *_binding_refusals(i, move, before_index, after_index, plan),
            *_read_refusals(i, move, before_index, after_index),
            *_lost_test_refusals(i, move, before_index, brings[0]),
            *_closure_refusals(i, move, before_index, plan),
            *_support_import_refusals(i, move, after_index),
        ]
    if refused:
        return refused, [], [], 0, 0, 0
    modules_of_moves = frozenset(m for move in rmap.moves for m in (move.from_, move.to))
    moved = modules_of_moves
    compared = sorted({rename_scopes.module_of_path(p) for p in changed if p.endswith(".py")} | modules_of_moves)
    sources, targets = sorted({m.from_ for m in rmap.moves}), sorted({m.to for m in rmap.moves})
    copies = _side(before, sources, plan.objects(with_copies=True), forms, moved, paths[0], brings[0])
    switches = _module_switches(before_index, after_index, compared, plan, moved)
    # the path rule rewrites a moved object's paths for its copy compare only: a module's own statements compare
    # with no path rewritten at either side
    old = _side(before, compared, plan.objects(with_copies=False) | switches, forms, moved, {}, brings[0])
    new = _side(after, compared, {}, forms, moved, {}, brings[1])
    homes = _side(after, targets, {}, forms, moved, paths[1], brings[1])
    differ: list[str] = []
    still: set[tuple[str, str]] = set()
    for i, move in enumerate(rmap.moves):
        test_move = rename_map.is_test_module(move.to)
        at_a_after = _declared(after_index, move.from_)
        for name in move.decls:
            if name in at_a_after:
                still.add((move.from_, name))
                text = "is still declared after the move" if test_move else ""
                differ.append(
                    f"moves[{i}]: {move.from_}:{name} {text}"
                    if test_move
                    else f"moves[{i}]: a re-point leaves {move.from_}:{name} in place"
                )
        for name in _moved_names(move):
            source = _statement_at(copies, move.from_, name)
            target = _statement_at(homes, move.to, name)
            assert source is not None
            if target is None:
                differ.append(f"moves[{i}]: {move.to}:{name} is not a copy of {move.from_}:{name}: {name}")
            elif source[0] != target[0]:
                label = _inner_label(source[1], target[1], name)
                differ.append(f"moves[{i}]: {move.to}:{name} is not a copy of {move.from_}:{name}: {label}")
    for module in compared:
        differ += _module_differences(module, old, new, plan, still, first_difference)
        if module in old.forms and module in new.forms:
            differ += _import_differences(module, old, new, plan, modules_of_moves, switches)
    statements = sum(len(new.forms[m]) for m in new.forms)
    objects = len(plan.leaves) + len(plan.copied)
    return [], _unique(differ), [], len(compared), statements, objects


def _unique(lines: list[str]) -> list[str]:
    seen: set[str] = set()
    return [line for line in lines if not (line in seen or seen.add(line))]


# The base split (the design note's §3.4).

CLASS_SETUP = ("setUp", "setUpClass", "tearDown", "tearDownClass")


def _members(cls: ast.ClassDef | None) -> list[tuple[str, str, ast.stmt]]:
    """A class's body statements, its docstring left out, as (name, text, statement): a def's or class's name, else
    the names an assignment binds, else statement <k>."""
    if cls is None:
        return []
    body = cls.body[1:] if cls.body and _is_docstring(cls.body[0]) else cls.body
    found = []
    for k, statement in enumerate(body, 1):
        name = ", ".join(sorted(bound_names(statement))) or f"statement {k}"
        found.append((name, ast.dump(statement, include_attributes=False), statement))
    return found


def _first_member_difference(old: list[tuple[str, str]], new: list[tuple[str, str, ast.stmt]]) -> str:
    for k in range(max(len(old), len(new))):
        if k >= len(old) or k >= len(new) or old[k][1] != new[k][1]:
            return new[k][0] if k < len(new) else old[k][0]
    return ""


def _is_test_method(name: str, statement: ast.stmt) -> bool:
    return isinstance(statement, (ast.FunctionDef, ast.AsyncFunctionDef)) and name.startswith("test")


def _class(index: dict[str, rename_scopes.PyModule], module: str, name: str) -> ast.ClassDef | None:
    node = _declared(index, module).get(name)
    return node if isinstance(node, ast.ClassDef) else None


def _base_objects(index: dict[str, rename_scopes.PyModule], module: str, cls: ast.ClassDef) -> list[str]:
    """Each base of a class as the object key it resolves to (<module>:<name>), or its text when it resolves to none."""
    found = rename_scopes.references(index, module, rename_scopes.Hierarchy(index))
    keys = []
    for base in cls.bases:
        reference = found.get(base)
        if isinstance(reference, rename_scopes.Binding) and reference.holder < 0 and not reference.scope:
            keys.append(f"{reference.module}:{reference.name}")
        else:
            keys.append(ast.dump(base, include_attributes=False))
    return keys


HEADER = (("decorator_list", "decorators"), ("keywords", "keywords"), ("type_params", "type parameters"))


def _header_difference(old: ast.ClassDef, new: ast.ClassDef | None, *, bases: bool = False) -> str:
    """The first part of a class's header that differs, its bases only when asked: what makes the class, or skips its
    tests. With no new class, the first part the old one has."""
    for part, what in (*HEADER, *([("bases", "bases")] if bases else [])):
        was, now = ([ast.dump(n) for n in getattr(cls, part)] if cls is not None else [] for cls in (old, new))
        if was != now:
            return what
    return ""


@dataclasses.dataclass(frozen=True)
class _ClassPair:
    """A class before and the class after that holds its members, all or its tests alone or all but its tests; both are
    equal as they are written, and are compared again with every name resolved."""

    at: str  # what a difference of the pair begins with
    old: tuple[str, str]  # (module, name)
    new: tuple[str, str]
    labels: list[str]  # the members compared, by name
    keep: Callable[[str, ast.stmt], bool]
    header: bool  # whether the two headers are one

    def difference(self, before: _Side, after: _Side, raw: ast.ClassDef) -> str:
        """The first member whose names stand for other objects, as a line; "" for none."""
        found = [_statement_at(side, *where) for side, where in ((before, self.old), (after, self.new))]
        old, new = (entry[1] if entry is not None else None for entry in found)
        if not isinstance(old, ast.ClassDef) or not isinstance(new, ast.ClassDef):
            return f"{self.at}: {self.new[1]}"
        # the resolved members of the old class, picked as the written ones are
        kept = [self.keep(name, statement) for name, _, statement in _members(raw)]
        resolved = [ast.dump(statement) for _, _, statement in _members(old)]
        if len(kept) != len(resolved):
            return f"{self.at}: {self.old[1]}"
        was = [text for text, keep in zip(resolved, kept, strict=True) if keep]
        now = [ast.dump(statement) for _, _, statement in _members(new)]
        if len(was) != len(now):
            return f"{self.at}: {self.old[1]}"
        for label, o, n in zip(self.labels, was, now, strict=True):
            if o != n:
                return f"{self.at}: {label}"
        if self.header and (what := _header_difference(old, new, bases=True)):
            return f"{self.at}: {what}"
        return ""


def _reads_super(statement: ast.stmt) -> bool:
    return any(isinstance(n, ast.Name) and n.id in ("super", "__class__") for n in ast.walk(statement))


def _split_refusals(
    i: int,
    move: rename_map.Move,
    before: dict[str, rename_scopes.PyModule],
    after: dict[str, rename_scopes.PyModule],
    plan: _Plan,
    hierarchy: rename_scopes.Hierarchy,
) -> list[str]:
    """What a split's compare cannot stand on: a class or a name it reads that a module binds twice, a class below a
    borrower, which loses the inherited runs unseen, and a test that asks for its class's base by super."""
    refused = [*_binding_refusals(i, move, before, after, plan), *_read_refusals(i, move, before, after)]
    for name in move.split:
        base = rename_scopes.Binding(move.from_, (), name)
        for module in sorted(before):
            for cls in before[module].tree.body:
                if not isinstance(cls, ast.ClassDef) or (module, cls.name) == (move.from_, name):
                    continue
                if base not in hierarchy.mro(rename_scopes.Binding(module, (), cls.name)):
                    continue
                if f"{move.from_}:{name}" not in _base_objects(before, module, cls):
                    refused.append(f"moves[{i}]: split {name}: {module}.{cls.name} inherits it through another class")
        for label, _, statement in _members(_class(before, move.from_, name)):
            if _is_test_method(label, statement) and _reads_super(statement):
                refused.append(f"moves[{i}]: split {name}: {label} reads super, which is another class after the split")
    return refused


def _support_names_again(
    i: int, move: rename_map.Move, modules: Collection[str], after: dict[str, rename_scopes.PyModule]
) -> list[str]:
    """The names a module takes from the support module and binds again. Those imports are the split's own, compared
    with nothing, and a second binding stands for another object than the module had."""
    refused: list[str] = []
    for module in sorted(m for m in modules if m in after):
        tree = after[module].tree
        counts = _binding_counts(tree)
        borrowed = {name for s in tree.body if _imports_of(s, move.to) for name in bound_names(s)}
        for name in sorted(name for name in borrowed if counts[name] > 1):
            refused.append(
                f"moves[{i}]: split {', '.join(move.split)}: {module} binds {name} again by an import of {move.to}"
            )
    return refused


def _imports_of(statement: ast.stmt, module: str) -> bool:
    if isinstance(statement, ast.ImportFrom):
        return statement.module == module or any(f"{statement.module}.{a.name}" == module for a in statement.names)
    return isinstance(statement, ast.Import) and any(a.name == module for a in statement.names)


def _resolved_differences(
    before: dict[str, str],
    after: dict[str, str],
    plan: _Plan,
    modules: list[str],
    pairs: list[_ClassPair],
    judged: Mapping[str, Collection[str]],
    written: dict[str, rename_scopes.PyModule],
    brought: tuple[rename_brings.Brings, rename_brings.Brings],
    plain: tuple[_Side, _Side],
    forms: Forms,
    first_difference: FirstDifference,
) -> list[str]:
    """The split's statements with every name resolved: the classes with the base and its copy taken for one object,
    and every other statement but an import with each as itself (plain: each side's forms with no object mapped)."""
    one = plan.objects(with_copies=True)
    old, new = (
        _side(texts, modules, one, forms, frozenset(), {}, brings)
        for texts, brings in zip((before, after), brought, strict=True)
    )
    plain_old, plain_new = plain
    differ = [line for pair in pairs if (line := pair.difference(old, new, _class(written, *pair.old)))]
    for module in (m for m in modules if m in plain_old.forms and m in plain_new.forms):
        was, now = (
            [
                form
                for form, names, node in zip(side.forms[module], side.names[module], side.nodes[module], strict=True)
                if not isinstance(node, (ast.Import, ast.ImportFrom))
                and not (isinstance(node, ast.ClassDef) and names <= frozenset(judged.get(module, ())))
            ]
            for side in (plain_old, plain_new)
        )
        if difference := first_difference(was, now):
            differ.append(f"{module}: {difference} differs")
    return differ


def _written_body(index: dict[str, rename_scopes.PyModule], module: str) -> list[ast.stmt]:
    """A module's top-level statements as its author wrote them, its docstring left out."""
    body = index[module].tree.body
    return body[1:] if body and _is_docstring(body[0]) else body


def _split_departing_imports(
    rmap: rename_map.RenameMap, before: dict[str, rename_scopes.PyModule], old: _Side, new: _Side
) -> dict[str, dict[int, frozenset[str]]]:
    """The imported names each split class's test module drops with the members that leave the class, by the import
    statement's position in the written body (_written_body): the rule a move's source module drops a name by
    (_departing_imports). The class itself stays, so a name its tests still read stays read after."""
    leaving: dict[str, set[str]] = {}
    for move in rmap.moves:
        leaving.setdefault(move.from_, set()).update(move.split)
    found: dict[str, dict[int, frozenset[str]]] = {}
    for module, names in sorted(leaving.items()):
        if module not in old.forms or module not in new.forms:
            continue
        # the forms may keep a docstring the written body leaves out; both end at the module's last statement
        shift = len(old.nodes[module]) - len(_written_body(before, module))
        found[module] = {k - shift: dropped for k, dropped in _departing_imports(module, old, new, names).items()}
    return found


def compare_split(
    before: dict[str, str],
    after: dict[str, str],
    rmap: rename_map.RenameMap,
    changed: frozenset[str],
    *,
    forms: Forms,
    first_difference: FirstDifference,
    paths: tuple[Paths, Paths] = ({}, {}),
) -> Result:
    """The split group's verdict (the design note's §3.4): each split class's copy test-free, the test module's class
    its tests alone on the copy, each borrower kept or rebased on the copy with its body unchanged, every inherited run
    a rebase removes listed, and every other statement of the modules compared in order. Each is compared as it is
    written, and again with its names resolved: the support module's imports, and those of it, are new, and the same
    text may read other objects. Returns (refused, differ, printed, modules, statements, objects)."""
    del paths
    bi, ai = rename_scopes.index_modules(before), rename_scopes.index_modules(after)
    changed_modules = {rename_scopes.module_of_path(p) for p in changed if p.endswith(".py")}
    plan, hierarchy = _plan(rmap, bi), rename_scopes.Hierarchy(bi)
    refused: list[str] = []
    for i, move in enumerate(rmap.moves):
        refused += _entry_refusals(i, move, bi, ai) or [
            *_support_import_refusals(i, move, ai),
            *_split_refusals(i, move, bi, ai, plan, hierarchy),
            *_support_names_again(i, move, changed_modules - {move.to}, ai),
        ]
    if refused:
        return refused, [], [], 0, 0, 0
    differ: list[str] = []
    lost: dict[str, str] = {}
    judged: dict[str, set[str]] = {}  # module -> its classes the split judges
    pairs: list[_ClassPair] = []
    for i, move in enumerate(rmap.moves):
        a, s = move.from_, move.to
        for c in move.split:
            old, base, kept = _class(bi, a, c), _class(ai, s, c), _class(ai, a, c)
            judged.setdefault(a, set()).add(c)
            judged.setdefault(s, set()).add(c)
            members = _members(old)
            tests = [(n, d) for n, d, st in members if _is_test_method(n, st)]
            rest = [(n, d) for n, d, st in members if not _is_test_method(n, st)]
            for name, _, statement in _members(kept):
                if name in CLASS_SETUP or isinstance(statement, (ast.Assign, ast.AnnAssign)):
                    refused.append(
                        f"moves[{i}]: split {c}: {name} stays in the test module; a split moves every statement but "
                        "the tests"
                    )
            if old is None or base is None or kept is None:
                differ.append(f"moves[{i}]: split {c}: {c}")
                continue
            label = _first_member_difference(rest, _members(base))
            if not label and [ast.dump(b) for b in old.bases] != [ast.dump(b) for b in base.bases]:
                label = "bases"
            label = label or _first_member_difference(tests, _members(kept))
            if not label and _base_objects(ai, a, kept) != [f"{s}:{c}"]:
                label = "bases"
            # the base takes the header along; what the test module's class has beside its base is new
            label = label or _header_difference(old, base) or _header_difference(kept, None)
            at = f"moves[{i}]: split {c}"
            if label:
                differ.append(f"{at}: {label}")
            else:
                pairs += [
                    _ClassPair(
                        at, (a, c), (s, c), [n for n, _ in rest], lambda n, st: not _is_test_method(n, st), True
                    ),
                    _ClassPair(at, (a, c), (a, c), [n for n, _ in tests], _is_test_method, False),
                ]
            test_names = [n for n, _ in tests]
            for module in sorted(bi):
                for borrower in bi[module].tree.body:
                    if not isinstance(borrower, ast.ClassDef) or (module, borrower.name) == (a, c):
                        continue
                    old_bases = _base_objects(bi, module, borrower)
                    if f"{a}:{c}" not in old_bases:
                        continue
                    judged.setdefault(module, set()).add(borrower.name)
                    now = _class(ai, module, borrower.name)
                    new_bases = _base_objects(ai, module, now) if now is not None else []
                    rebased = [f"{s}:{c}" if key == f"{a}:{c}" else key for key in old_bases]
                    body = [(n, d) for n, d, _ in _members(borrower)]
                    what = "absent" if now is None else _first_member_difference(body, _members(now))
                    if not what and new_bases not in (old_bases, rebased):
                        what = "bases"
                    what = what or _header_difference(borrower, now)
                    at = f"split {c}: {module}.{borrower.name}"
                    if what:
                        differ.append(f"{at}: {what}")
                    else:
                        where, labels = (module, borrower.name), [n for n, _ in body]
                        pairs.append(_ClassPair(at, where, where, labels, lambda n, st: True, True))
                    if new_bases == rebased and rebased != old_bases:
                        own = {n for n, _, _ in _members(borrower)}
                        for name in test_names:
                            if name not in own:
                                lost[f"py:{module}.{borrower.name}.{name}"] = c
    removed = [entry.id for entry in rmap.removed]
    for j, test_id in enumerate(removed):
        if test_id not in lost:
            refused.append(f"removed[{j}]: {test_id} is not an inherited run this split removes")
    if refused:
        return refused, [], [], 0, 0, 0
    differ += [
        f"split {lost[i]}: {i} is no longer run and removed does not list it" for i in sorted(lost) if i not in removed
    ]
    supports = {move.to for move in rmap.moves}
    brought = rename_brings.Brings(bi), rename_brings.Brings(ai)
    modules = sorted(changed_modules | set(judged))
    # each side's forms with no object mapped: what the resolved compare and the departing imports read
    plain_old, plain_new = (
        _side(texts, modules, {}, forms, frozenset(), {}, brings)
        for texts, brings in zip((before, after), brought, strict=True)
    )
    plain = (plain_old, plain_new)
    differ += _resolved_differences(
        before, after, plan, modules, pairs, judged, bi, brought, plain, forms, first_difference
    )
    departing = _split_departing_imports(rmap, bi, *plain)
    statements = 0
    for module in modules:
        sides = []
        for index, dropped in ((bi, departing.get(module, {})), (ai, {})):
            if module not in index:
                sides.append(None)
                continue
            side: list[tuple[str, str]] = []
            for k, st in enumerate(_written_body(index, module)):
                if (isinstance(st, ast.ClassDef) and st.name in judged.get(module, set())) or any(
                    _imports_of(st, support) for support in supports
                ):
                    continue
                text = _dump_without(st, dropped[k]) if k in dropped else ast.dump(st, include_attributes=False)
                if text is not None:
                    label = st.name if isinstance(st, (ast.ClassDef, ast.FunctionDef)) else f"statement {k + 1}"
                    side.append((label, text))
            sides.append(side)
        old_side, new_side = sides
        statements += len(new_side or [])
        # the supports' imports are compared nowhere else
        gained = brought[1].bringing(module) if module in judged and module in ai else []
        gained = [name for name in gained if module not in bi or brought[0].name_is_free(module, name)]
        differ += [f"{module}: import {name} may bring tests" for name in gained]
        if old_side is None or new_side is None:
            # a module on one side only (the new support module) holds imports and the split classes alone
            one_sided = new_side if new_side is not None else old_side or []
            if rest := [label for label, text in one_sided if not text.startswith(("Import(", "ImportFrom("))]:
                differ.append(f"{module}: {rest[0]} differs")
            continue
        if difference := first_difference(old_side, new_side):
            differ.append(f"{module}: {difference} differs")
    return [], _unique(differ), [], len(modules), statements, len(rmap.moves) + len(rmap.removed)
