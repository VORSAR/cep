"""The Python proof's moves (the design note's §3.3, §3.3a and §3.4): a copy into a support module, a re-point of the
borrowers onto it, a test move between test modules, and a base split with the inherited runs it removes."""

import ast
import dataclasses
import re
from collections.abc import Callable, Collection, Mapping

from gate.bench import rename_map, rename_scopes

# The canonical forms a move compares (renamecheck.object_forms): (index, modules, objects) → each module's top-level
# statements as (label, dump), every reference to an object <module>:<name> of objects keyed as the object it maps to.
Paths = Mapping[tuple[str, int, int], str]  # (module, line, column) of a path expression → the repository path
Forms = Callable[
    [dict[str, rename_scopes.PyModule], list[str], dict[str, str], Paths], dict[str, list[tuple[str, str]]]
]
FirstDifference = Callable[[list[tuple[str, str]], list[tuple[str, str]]], str]
# What every rule module's compare returns: (refused, differ, printed, modules, statements, objects).
Result = tuple[list[str], list[str], list[str], int, int, int]

HARNESS_FUNCTIONS = ("setUpModule", "tearDownModule", "load_tests")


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
    """The map's moves read as objects: (from module, name) → to module for what leaves its module (a re-point's and a
    test move's decls), and for what is copied (copies); the names each module gains."""

    leaves: dict[tuple[str, str], str]
    copied: dict[tuple[str, str], str]
    gains: dict[str, frozenset[str]]

    def objects(self, *, with_copies: bool) -> dict[str, str]:
        pairs = {**self.leaves, **(self.copied if with_copies else {})}
        return {f"{a}:{x}": f"{to}:{x}" for (a, x), to in sorted(pairs.items())}


def _plan(rmap: rename_map.RenameMap) -> _Plan:
    leaves: dict[tuple[str, str], str] = {}
    copied: dict[tuple[str, str], str] = {}
    gains: dict[str, set[str]] = {}
    for move in rmap.moves:
        for name in move.decls:
            leaves[(move.from_, name)] = move.to
            if rename_map.is_test_module(move.to):  # a re-point's to holds its name at both sides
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


@dataclasses.dataclass
class _Side:
    """One side's forms of a set of modules, each statement with the names it binds and its rewritten node."""

    index: dict[str, rename_scopes.PyModule]
    forms: dict[str, list[tuple[str, str]]]
    names: dict[str, list[frozenset[str]]]
    nodes: dict[str, list[ast.stmt]]
    imports: dict[str, list[bool]]
    uses: dict[str, list[frozenset[str]]]  # the names each statement reads, before the rewrite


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
) -> _Side:
    """The canonical forms of modules (each present in texts), with each statement's bound names read before the
    rewrite: a statement the forms drop (the docstring) is the body's first."""
    index = rename_scopes.index_modules(texts)
    present = sorted(m for m in modules if m in index)
    # the names are read before the forms rewrite every name to its key
    original = {
        m: [(bound_names(s), _imports_moved(s, moved), _names_read(s)) for s in index[m].tree.body] for m in present
    }
    computed = forms(index, present, objects, paths)
    names: dict[str, list[frozenset[str]]] = {}
    imports: dict[str, list[bool]] = {}
    uses: dict[str, list[frozenset[str]]] = {}
    for m in present:
        kept = original[m][len(original[m]) - len(computed[m]) :]
        names[m] = [n for n, _, _ in kept]
        imports[m] = [i for _, i, _ in kept]
        uses[m] = [u for _, _, u in kept]
    nodes = {m: list(index[m].tree.body) for m in present}
    return _Side(index, computed, names, nodes, imports, uses)


def _names_read(statement: ast.stmt) -> frozenset[str]:
    return frozenset(node.id for node in ast.walk(statement) if isinstance(node, ast.Name))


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


def _from_source(importer: rename_scopes.PyModule, node: ast.ImportFrom) -> str:
    """The module a from-import reads, a relative one resolved against the importer's package."""
    if not node.level:
        return node.module or ""
    package = importer.module if importer.path.endswith("/__init__.py") else importer.module.rpartition(".")[0]
    for _ in range(node.level - 1):
        package = package.rpartition(".")[0]
    return f"{package}.{node.module}" if node.module else package


def _read_unseen(side: _Side, module: str) -> Callable[[str], bool]:
    """Whether a name a module binds may be read at a side in a way the module's own statements do not show: another
    module imports it from the module (or imports * from it), or reads it as an attribute through an import of the
    module, or the module names it in a string or reads its own namespace (globals(), vars(), sys.modules[__name__])."""
    imported: set[str] = set()
    every = False
    for other in sorted(side.index):
        tree = side.index[other].tree
        through: set[str] = set()  # the spellings that name the module in other: an alias, or its dotted path
        for node in ast.walk(tree):
            if isinstance(node, ast.ImportFrom):
                source = _from_source(side.index[other], node)
                for alias in node.names:
                    if source == module:
                        every |= alias.name == "*"
                        imported.add(alias.name)
                    elif f"{source}.{alias.name}" == module:
                        through.add(alias.asname or alias.name)
            elif isinstance(node, ast.Import):
                through.update(alias.asname or alias.name for alias in node.names if alias.name == module)
        if through:
            imported.update(
                node.attr
                for node in ast.walk(tree)
                if isinstance(node, ast.Attribute) and ast.unparse(node.value) in through
            )
    tree = side.index[module].tree if module in side.index else ast.Module(body=[], type_ignores=[])
    strings = [n.value for n in ast.walk(tree) if isinstance(n, ast.Constant) and isinstance(n.value, str)]
    every |= any(
        (isinstance(n, ast.Call) and isinstance(n.func, ast.Name) and n.func.id in ("globals", "vars"))
        or (isinstance(n, (ast.Subscript, ast.Attribute)) and ast.unparse(n).startswith("sys.modules"))
        for n in ast.walk(tree)
    )

    def unseen(name: str) -> bool:
        word = re.compile(rf"(?<![A-Za-z0-9_]){re.escape(name)}(?![A-Za-z0-9_])")
        return every or name in imported or any(word.search(text) for text in strings)

    return unseen


def _arriving_imports(module: str, before: _Side, after: _Side, plan: _Plan) -> dict[int, frozenset[str]]:
    """The imported names a module gains for what arrives in it, by the import statement's position at the after
    side: a copy's objects in a support module, a test move's in a test module. Each is a name the module did not
    hold before that only the arrived objects read."""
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
            if name not in held and _only_read_by(after, module, k, name, arrived)
        )
        if gained:
            found[k] = gained
    return found


def _departing_imports(module: str, before: _Side, after: _Side, plan: _Plan) -> dict[int, frozenset[str]]:
    """The imported names a module drops with what leaves it, by the import statement's position at the before side:
    each a name only the leaving objects read, that the module neither binds nor reads after, and that nothing reads
    after in a way its statements do not show (_read_unseen)."""
    leaving = {x for (m, x) in plan.leaves if m == module}
    if not leaving:
        return {}
    still = set().union(*after.names[module], *after.uses[module])
    unseen = _read_unseen(after, module)
    found: dict[int, frozenset[str]] = {}
    for k in range(len(before.nodes[module])):
        if before.imports[module][k]:
            continue
        dropped = frozenset(
            name
            for name in _alias_names(before, module, k)
            if name not in still and _only_read_by(before, module, k, name, leaving) and not unseen(name)
        )
        if dropped:
            found[k] = dropped
    return found


def _import_without(side: _Side, module: str, k: int, names: frozenset[str]) -> tuple[str, str] | None:
    """The form of the import statement at k with the aliases binding names taken out; None when none is left."""
    node = side.nodes[module][k]
    assert isinstance(node, (ast.Import, ast.ImportFrom))
    aliases = [a for a, name in zip(node.names, _alias_names(side, module, k), strict=True) if name not in names]
    if not aliases:
        return None
    # the node itself dumped with fewer aliases, so every other field an import holds is printed as Python gives it
    every = node.names
    node.names = aliases
    try:
        return side.forms[module][k][0], ast.dump(node, include_attributes=False)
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


def _harness(index: dict[str, rename_scopes.PyModule], module: str) -> dict[str, str]:
    """A module's harness, the module docstring excluded: setUpModule, tearDownModule and load_tests by name, and each
    module-level expression statement (an addModuleCleanup call among them) as expression <k>; name → its text."""
    if module not in index:
        return {}
    harness: dict[str, str] = {}
    expressions = 0
    for k, statement in enumerate(index[module].tree.body):
        if isinstance(statement, (ast.FunctionDef, ast.AsyncFunctionDef)) and statement.name in HARNESS_FUNCTIONS:
            harness[statement.name] = ast.unparse(statement).replace("\n", " ")
        elif isinstance(statement, ast.Expr) and not (k == 0 and _is_docstring(statement)):
            expressions += 1
            harness[f"expression {expressions}"] = ast.unparse(statement)
    return harness


def _harness_differences(a: str, b: str, old: dict[str, str], new: dict[str, str]) -> list[str]:
    return [
        f"harness {a} -> {b}: {name}: before {old.get(name, 'none')}; after {new.get(name, 'none')}"
        for name in sorted(old.keys() | new.keys())
        if old.get(name) != new.get(name)
    ]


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


def _from_imports(tree: ast.Module, module: str) -> list[int]:
    """The positions of a module's top-level `from <module> import …` statements."""
    return [
        k
        for k, statement in enumerate(tree.body)
        if isinstance(statement, ast.ImportFrom) and statement.module == module and not statement.level
    ]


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
    read at the after side, and read after in no way its statements do not show (_read_unseen; the rule
    _departing_imports applies to every other import)."""
    leaving = {x for (m, x) in plan.leaves if m == module}
    if not leaving:
        return set()
    still = set().union(*after.names[module], *after.uses[module])
    unseen = _read_unseen(after, module)
    return {
        name
        for k, names in at.items()
        for name in names
        if name not in still and _only_read_by(before, module, k, name, leaving) and not unseen(name)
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
    # at most one new import statement per support module a name moves to; one statement may serve several entries
    for to in sorted(set(plan.leaves.values())):
        at_before = _from_imports(before.index[module].tree, to)
        at_after = _from_imports(after.index[module].tree, to)
        if len(at_after) > len(at_before) + 1:
            return [f"{module}: statement {at_after[len(at_before) + 1] + 1} differs"]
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
    clauses). A module on one side only is accounted when it holds nothing but the move's objects, imports, __all__ and
    its docstring."""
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
        side, exempt = (after, gains | {"__all__"}) if module in after.forms else (before, leaving)
        rest = [
            form
            for form, names, node in zip(side.forms[module], side.names[module], side.nodes[module], strict=True)
            if not (names and names <= exempt) and not isinstance(node, (ast.Import, ast.ImportFrom))
        ]  # a module on one side only may hold any import
        return [f"{module}: {rest[0][0]} differs"] if rest else []
    old = kept(before, leaving, _departing_imports(module, before, after, plan))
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
    plan = _plan(rmap)
    before_index, after_index = rename_scopes.index_modules(before), rename_scopes.index_modules(after)
    refused: list[str] = []
    for i, move in enumerate(rmap.moves):
        entry = _entry_refusals(i, move, before_index, after_index)
        refused += entry or [
            *_closure_refusals(i, move, before_index, plan),
            *_support_import_refusals(i, move, after_index),
        ]
    if refused:
        return refused, [], [], 0, 0, 0
    modules_of_moves = frozenset(m for move in rmap.moves for m in (move.from_, move.to))
    moved = modules_of_moves
    compared = sorted({rename_scopes.module_of_path(p) for p in changed if p.endswith(".py")} | modules_of_moves)
    copies = _side(
        before, sorted({m.from_ for m in rmap.moves}), plan.objects(with_copies=True), forms, moved, paths[0]
    )
    switches = _module_switches(before_index, after_index, compared, plan, moved)
    # the path rule rewrites a moved object's paths for its copy compare only: a module's own statements compare
    # with no path rewritten at either side
    old = _side(before, compared, plan.objects(with_copies=False) | switches, forms, moved, {})
    new = _side(after, compared, {}, forms, moved, {})
    homes = _side(after, sorted({m.to for m in rmap.moves}), {}, forms, moved, paths[1])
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
        for name in (*move.decls, *(c.from_.partition(":")[2] for c in move.copies)):
            source = _statement_at(copies, move.from_, name)
            target = _statement_at(homes, move.to, name)
            assert source is not None
            if target is None:
                differ.append(f"moves[{i}]: {move.to}:{name} is not a copy of {move.from_}:{name}: {name}")
            elif source[0] != target[0]:
                label = _inner_label(source[1], target[1], name)
                differ.append(f"moves[{i}]: {move.to}:{name} is not a copy of {move.from_}:{name}: {label}")
        for path in sorted(after):
            module = rename_scopes.module_of_path(path) if path.endswith(".py") else ""
            if module not in after_index:
                continue
            for node in ast.walk(after_index[module].tree):
                if isinstance(node, ast.ImportFrom) and node.module == move.from_ and not node.level:
                    for alias in node.names:
                        if alias.name in move.decls and (move.from_, alias.name) not in still:
                            differ.append(
                                f"moves[{i}]: {move.from_}:{alias.name} is deleted but {path}:{node.lineno} "
                                f"still imports it from {move.from_}"
                            )
        if test_move:
            a_old, b_old = _harness(before_index, move.from_), _harness(before_index, move.to)
            a_new, b_new = _harness(after_index, move.from_), _harness(after_index, move.to)
            differ += _harness_differences(move.from_, move.to, a_old, b_new)
            if move.from_ in after_index:
                differ += _harness_differences(move.from_, move.from_, a_old, a_new)
            if move.to in before_index:
                differ += _harness_differences(move.to, move.to, b_old, b_new)
    importing = set()
    for line in differ:
        if " still imports it from " in line:
            importing.add(line.rpartition(" but ")[2].partition(":")[0])
    for module in compared:
        differ += _module_differences(module, old, new, plan, still, first_difference)
        if module in old.forms and module in new.forms and _path_of(new, module) not in importing:
            differ += _import_differences(module, old, new, plan, modules_of_moves, switches)
    statements = sum(len(new.forms[m]) for m in new.forms)
    objects = len(plan.leaves) + len(plan.copied)
    return [], _unique(differ), [], len(compared), statements, objects


def _path_of(side: _Side, module: str) -> str:
    return side.index[module].path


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


def _imports_of(statement: ast.stmt, module: str) -> bool:
    if isinstance(statement, ast.ImportFrom):
        return statement.module == module or any(f"{statement.module}.{a.name}" == module for a in statement.names)
    return isinstance(statement, ast.Import) and any(a.name == module for a in statement.names)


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
    a rebase removes listed, and every other statement of the modules compared in order. Returns (refused, differ,
    printed, modules, statements, objects)."""
    del forms, paths  # the split compares the classes' own text: no name moves into another module's spelling
    bi, ai = rename_scopes.index_modules(before), rename_scopes.index_modules(after)
    refused: list[str] = []
    for i, move in enumerate(rmap.moves):
        refused += _entry_refusals(i, move, bi, ai) or _support_import_refusals(i, move, ai)
    if refused:
        return refused, [], [], 0, 0, 0
    differ: list[str] = []
    lost: dict[str, str] = {}
    judged: dict[str, set[str]] = {}  # module -> its classes the split judges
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
            if label:
                differ.append(f"moves[{i}]: split {c}: {label}")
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
                    if what:
                        differ.append(f"split {c}: {module}.{borrower.name}: {what}")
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
    modules = sorted({rename_scopes.module_of_path(p) for p in changed if p.endswith(".py")} | set(judged))
    statements = 0
    for module in modules:
        sides = []
        for index in (bi, ai):
            if module not in index:
                sides.append(None)
                continue
            body = index[module].tree.body
            body = body[1:] if body and _is_docstring(body[0]) else body
            sides.append(
                [
                    (
                        f"statement {k}" if not isinstance(st, (ast.ClassDef, ast.FunctionDef)) else st.name,
                        ast.dump(st, include_attributes=False),
                    )
                    for k, st in enumerate(body, 1)
                    if not (isinstance(st, ast.ClassDef) and st.name in judged.get(module, set()))
                    and not any(_imports_of(st, support) for support in supports)
                ]
            )
        old_side, new_side = sides
        statements += len(new_side or [])
        if old_side is None or new_side is None:
            # a module on one side only (the new support module) holds imports and the split classes alone
            one_sided = new_side if new_side is not None else old_side or []
            if rest := [label for label, text in one_sided if not text.startswith(("Import(", "ImportFrom("))]:
                differ.append(f"{module}: {rest[0]} differs")
            continue
        if difference := first_difference(old_side, new_side):
            differ.append(f"{module}: {difference} differs")
    return [], _unique(differ), [], len(modules), statements, len(rmap.moves) + len(rmap.removed)
