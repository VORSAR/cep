"""The Python rename proof: compare, the canonical forms, the scope rules and the command line. The rename map and its
loader are gate/bench/rename_map.py."""

import ast
import builtins
import dataclasses
import io
import os
import posixpath
import re
import signal
import symtable
import sys
import tokenize
from collections.abc import Mapping, Sequence

if __name__ == "__main__":
    # -I keeps the script's directory and the working directory off sys.path: this tree's root goes first by hand, so
    # gate.bench resolves to the pinned proof tree, never to the repo under test.
    sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))

from gate import term
from gate.bench import (
    gorun,
    mutate,
    rename_editscope,
    rename_lawfiles,
    rename_lookups,
    rename_map,
    rename_members,
    rename_nets,
    rename_others,
    rename_pairing,
    rename_paths,
    rename_pybodies,
    rename_pymoves,
    rename_reach,
    rename_repo,
    rename_rows,
    rename_scopes,
    rename_strings,
    testlist,
)
from gate.runner import suppressions

# The pure core: the refusals in order, then every compared module's canonical form.

GO_MAP_REFUSAL = "the map renames Go objects; run astequal -renames"
NOTHING_COMPARED_REFUSAL = "the map renames Python objects but no .py file differs; nothing was compared"
STRING_RULE_MISSING_REFUSAL = "py: the string rule is not built yet; the proof cannot judge strings"

# The scope relations of the new-name refusals by scope, as a refusal prints them (the Go proof's texts).
SAME_SCOPE = "in the same scope as"
INSIDE_SCOPE = "in a scope inside"
ENCLOSING_SCOPE = "in a scope enclosing"


@dataclasses.dataclass(frozen=True)
class Verdict:
    refused: tuple[str, ...]
    differ: tuple[str, ...]
    linked: tuple[str, ...]
    checked: tuple[str, ...]
    modules: int
    statements: int
    renamed: int
    read: tuple[str, ...] = ()  # "read by the reviewers: <path>": each changed .md file
    rows: tuple[str, ...] = ()  # "<p> -> <p'>: <kind>: <before rows> -> <after rows>": the rows that run a moved module
    group: str = "rename"  # the map's group (rename_map.map_group), which picked the compare


def not_built_refusal(group: str) -> str:
    """The refusal of a group whose compare is not in this build: nothing is compared, so nothing passes."""
    return f"{group}: the Python proof of this kind is not built yet"


def _is_go_kind(rmap: rename_map.RenameMap) -> bool:
    """Whether a schema-2 map's group is a Go kind: a Go moves entry, a merge, or a go: id removed or changed."""
    return (
        bool(rmap.merges)
        or any(not rename_map.is_py_module(move.from_) for move in rmap.moves)
        or any(entry.id.startswith("go:") for entry in (*rmap.removed, *rmap.changed))
    )


def compare_group(
    before: dict[str, str],
    after: dict[str, str],
    rmap: rename_map.RenameMap,
    changed: frozenset[str],
    *,
    reanchor_pairs: dict[str, frozenset[str]] | None = None,
    after_py_ids: frozenset[str] = frozenset(),
) -> Verdict:
    """The verdict of one commit under its map's group (rule 19): a schema-1 map and the rename group take compare; a Go
    kind is the Go proof's; every other group its rule module's compare, which returns (refused, differ, printed,
    modules, statements, objects), the re-anchor's (differ, refused) over gate/nets.json with the committed maps' pairs
    and the after side's Python test ids. A compare this build lacks is refused, never passed. A move, a split, a
    removal and a body change are judged only on two sides that keep the reach rule (rename_reach)."""
    group = rename_map.map_group(rmap)
    if group == "rename":
        return compare(before, after, rmap, changed)
    if _is_go_kind(rmap):
        return Verdict((GO_MAP_REFUSAL,), (), (), (), 0, 0, 0, group=group)
    if group == "re-anchor":
        reanchor = getattr(rename_nets, "compare_reanchor", None)
        if reanchor is None:
            return Verdict((not_built_refusal(group),), (), (), (), 0, 0, 0, group=group)
        nets_before = before.get(rename_map.NETS_FILE, "").encode()
        nets_after = after.get(rename_map.NETS_FILE, "").encode()
        differ, refused = reanchor(nets_before, nets_after, rmap, reanchor_pairs or {}, after_py_ids)
        printed = tuple(rename_nets.reanchor_printed(rmap))  # the Go test fields, judged by the Go proof
        return Verdict(tuple(refused), tuple(differ), (), printed, 0, 0, len(rmap.edits), group=group)
    module, name = GROUP_COMPARES[group]
    group_compare = getattr(module, name, None)
    if group_compare is None:
        return Verdict((not_built_refusal(group),), (), (), (), 0, 0, 0, group=group)
    ground = rename_reach.Ground(before, after)  # the rule every later judgement of who reads a name relies on
    if unsound := ground.refusals(rmap, changed):
        return Verdict(tuple(unsound), (), (), (), 0, 0, 0, group=group)
    if group == "move":
        # §3.2's path rule for the moves across directories: its refusals, and each side's path targets
        before_index, after_index = rename_scopes.index_modules(before), rename_scopes.index_modules(after)
        if path_refused := rename_paths.path_refusals(before_index, after_index, rmap):
            return Verdict(tuple(path_refused), (), (), (), 0, 0, 0, group=group)
        paths = rename_paths.rebased_targets(before_index, after_index, rmap)
        result = group_compare(
            before, after, rmap, changed, forms=object_forms, first_difference=_first_difference, paths=paths
        )
    else:
        result = group_compare(before, after, rmap, changed, forms=object_forms, first_difference=_first_difference)
    refused, differ, printed, modules, statements, objects = result
    # every other changed path takes the rules it takes in a rename; the group's own .py modules and the plant files
    # the map names are accounted for by the group's compare
    plants = {plant for entry in (*rmap.removed, *rmap.changed) for plant in entry.proof.plants or ()}
    others = rename_others.judge_other_files(
        before,
        after,
        rmap,
        frozenset(p for p in changed if not p.endswith(".py") and p not in plants),
        compare_mutant_sides,
    )
    refused = [*refused, *others.refused, *floor_pair_refusals(before, rmap)]
    if refused:
        return Verdict(tuple(refused), (), (), (), 0, 0, 0, group=group)
    differ = [*differ, *others.differ]
    return Verdict((), tuple(differ), (), tuple(printed), modules, statements, objects, others.read, group=group)


# Each Python group's compare (the design note's §3.1), looked up when called, so a group whose compare this build lacks
# is refused by name.
GROUP_COMPARES = {
    "move": (rename_pymoves, "compare_moves"),
    "split": (rename_pymoves, "compare_split"),
    "removal": (rename_pybodies, "compare_removed"),
    "body change": (rename_pybodies, "compare_changed"),
}


def object_forms(
    index: dict[str, rename_scopes.PyModule],
    modules: list[str],
    objects: dict[str, str],
    paths: Mapping[tuple[str, int, int], str] | None = None,
) -> dict[str, list[tuple[str, str]]]:
    """_canonical_forms with no spelling, every reference to a top-level object <module>:<name> of objects keyed as
    the object it maps to: the forms a move compares, the rule modules' one way to the canonical form."""
    return _canonical_forms(index, modules, {}, {}, objects=objects, paths=paths)


def compare(
    before: dict[str, str],
    after: dict[str, str],
    rmap: rename_map.RenameMap,
    changed: frozenset[str],
    *,
    leftover_scan: bool = True,
) -> Verdict:
    """The Python proof's verdict on one rename commit: before/after map a repo-relative path to its text,
    changed is every path that differs. Refused (every refusal, nothing compared) or the differences, module by module
    in canonical form; else, when nothing differs, the leftover scan over the after side's non-.py texts: its
    refusals, or its printed lines (checked) and the counts. Rule N's mutant compare (tie 2) passes leftover_scan
    False: its sides are Python files only, so the scan would find no file and refuse every kept entry."""
    if rmap.go:
        return Verdict((GO_MAP_REFUSAL,), (), (), (), 0, 0, 0)
    refused: list[str] = []
    if rmap.py and not any(p.endswith(".py") for p in changed):
        refused.append(NOTHING_COMPARED_REFUSAL)
    before_index, after_index = rename_scopes.index_modules(before), rename_scopes.index_modules(after)
    resolved, unresolved = rename_scopes.resolve_entries(before_index, rmap)
    refused += unresolved
    refused += scope_refusals(before_index, rmap, resolved)
    refused += rename_scopes.scope_form_refusals(before_index)
    member_refused, linked = rename_members.member_refusals(before_index, rmap, resolved)
    refused += member_refused
    refused += rename_lookups.lookup_refusals(before_index, rmap, resolved)
    refused += rename_paths.path_refusals(before_index, after_index, rmap)
    string_rule = getattr(rename_strings, "string_refusals", None)
    if string_rule is None:
        refused.append(STRING_RULE_MISSING_REFUSAL)
    else:
        refused += string_rule(before_index, after_index, rmap, resolved, before, after)
    others = rename_others.judge_other_files(before, after, rmap, changed, compare_mutant_sides)
    refused += others.refused
    refused += floor_pair_refusals(before, rmap)
    edited, edited_by = _literals_applied(before, rmap)
    refused += _unparsable_literal_refusals(rmap, edited, edited_by)
    if refused:
        return Verdict(tuple(refused), (), tuple(linked), (), 0, 0, 0)
    # the scan reads the before modules' trees, which the canonical forms below rewrite in place: it runs first, and
    # its verdict counts only when nothing differs
    scan_refused, printed = (
        _leftover_scan(before_index, before, after, rmap, changed, resolved) if leftover_scan else ([], [])
    )
    pairs = _compared_modules(before_index, after_index, rmap, changed, resolved)
    spellings = {binding: rmap.py[i].to for i, binding in resolved}
    moves = _module_moves(rmap)
    compared_index = {**before_index, **rename_scopes.index_modules(edited)}
    compared_before = {**before, **edited}
    spellings |= rename_scopes.reimported_spellings(compared_index, spellings)
    # the path rule reads the trees the forms rewrite, so its targets are taken first
    before_paths, after_paths = rename_paths.rebased_targets(before_index, after_index, rmap)
    before_forms = _canonical_forms(compared_index, [b for b, _ in pairs if b], spellings, moves, paths=before_paths)
    after_forms = _canonical_forms(after_index, [a for _, a in pairs if a], {}, {}, paths=after_paths)
    differ: list[str] = []
    statements = 0
    for before_name, after_name in pairs:
        old = before_forms.get(before_name, [])
        new = after_forms.get(after_name, [])
        statements += len(new)
        difference = _first_difference(old, new)
        if not difference and before_name and after_name:
            difference = _directive_comment_difference(
                compared_before[compared_index[before_name].path], after[after_index[after_name].path], rmap
            )
        if difference:
            differ.append(f"{after_name or before_name}: {difference} differs")
    differ += others.differ
    if differ:
        return Verdict((), tuple(differ), tuple(linked), (), len(pairs), statements, len(resolved), others.read)
    if scan_refused:
        return Verdict(tuple(scan_refused), (), tuple(linked), (), 0, 0, 0)
    return Verdict((), (), tuple(linked), tuple(printed), len(pairs), statements, len(resolved), others.read)


def compare_mutant_sides(
    before: dict[str, str], after: dict[str, str], rmap: rename_map.RenameMap, changed: frozenset[str]
) -> tuple[tuple[str, ...], tuple[str, ...]]:
    """Tie 2's compare of a net's two mutant sides (rename_nets.python_mutants): compare with the leftover
    scan left to the commit's own compare (the mutant sides hold Python files only); (the refusals, the differences).
    """
    verdict = compare(before, after, rmap, changed, leftover_scan=False)
    return verdict.refused, verdict.differ


def _leftover_scan(
    before_index: dict[str, rename_scopes.PyModule],
    before: dict[str, str],
    after: dict[str, str],
    rmap: rename_map.RenameMap,
    changed: frozenset[str],
    resolved: list[tuple[int, rename_scopes.Binding]],
) -> tuple[list[str], list[str]]:
    """The leftover scan over every after-side text but the commit's own map, which spells every old name by
    construction (rename_others.changed_file_rule's THE_MAP row); an unchanged path's before text is its after text."""
    scanned = {path: text for path, text in after.items() if not (path in changed and rename_others.is_map_path(path))}
    unchanged = {path: text for path, text in after.items() if path not in changed}
    return rename_editscope.scan_refusals(before_index, {**unchanged, **before}, scanned, _text_edits(rmap), resolved)


def floor_pair_refusals(before: dict[str, str], rmap: rename_map.RenameMap) -> list[str]:
    """Each integer min_wants edit of a registry row without its equal edit on the row's law instrument, and the
    reverse, read on the before side's two files (rename_lawfiles.min_wants_pair_refusals)."""
    registry, law = (before.get(f, "").encode() for f in (rename_map.REGISTRY_FILE, rename_map.LAW_FILE))
    return rename_lawfiles.min_wants_pair_refusals(registry, law, rmap)


def _text_edits(rmap: rename_map.RenameMap) -> rename_map.RenameMap:
    """The map as the text rules read it: an integer edit (a row's min_wants) holds no text, so its from and to are
    empty there, as the Go proof holds them; every edit keeps its index."""
    edits = tuple(dataclasses.replace(e, from_="", to="") if isinstance(e.from_, int) else e for e in rmap.edits)
    return dataclasses.replace(rmap, edits=edits)


def _literals_applied(before: dict[str, str], rmap: rename_map.RenameMap) -> tuple[dict[str, str], dict[str, int]]:
    """Each before-side .py file a literals entry edits, with every such entry applied at the span rename_strings
    locates: a copy for the canonical compare only; the scan and kept mapping read the real before
    text. An entry not located (rename_strings refuses it) is left out; of two overlapping entries, the later one in
    the file is applied and the other left out. Also each edited path's first applied entry's index."""
    spans: dict[str, list[tuple[int, int, str]]] = {}
    first_entry: dict[str, int] = {}
    for i, literal in enumerate(rmap.literals):
        path = rename_strings.before_path(rmap, literal.file)
        if not literal.file.endswith(".py") or path not in before:
            continue
        start, message = rename_strings.locate_literal(i, literal, before[path])
        if not message:
            spans.setdefault(path, []).append((start, start + len(literal.from_), literal.to))
            first_entry.setdefault(path, i)
    edited: dict[str, str] = {}
    for path in sorted(spans):
        text, end_bound = before[path], len(before[path])
        for start, end, to in sorted(spans[path], reverse=True):
            if end <= end_bound:
                text, end_bound = text[:start] + to + text[end:], start
        edited[path] = text
    return edited, first_entry


def _unparsable_literal_refusals(
    rmap: rename_map.RenameMap, edited: dict[str, str], first_entry: dict[str, int]
) -> list[str]:
    """A refusal for each before-side module a literals entry leaves unparsable, naming the file's first applied
    entry."""
    refusals: list[str] = []
    for path in sorted(edited):
        try:
            ast.parse(edited[path], path)
            symtable.symtable(edited[path], path, "exec")
        except SyntaxError as e:
            literal = rmap.literals[first_entry[path]]
            refusals.append(
                f"literals[{first_entry[path]}]: {literal.file}:{literal.line}: "
                f"the module does not parse after the literal: {e.msg}"
            )
    return refusals


def _module_moves(rmap: rename_map.RenameMap) -> dict[str, str]:
    """Every files[] entry of a .py module: its before module → its after module."""
    return {
        rename_scopes.module_of_path(f.from_): rename_scopes.module_of_path(f.to)
        for f in rmap.files
        if f.from_.endswith(".py") and f.to.endswith(".py")
    }


def _imported_modules(index: dict[str, rename_scopes.PyModule], module: rename_scopes.PyModule) -> set[str]:
    """The repo modules a module's import statements name (anywhere in it; a relative import is left out)."""
    found: set[str] = set()
    for node in ast.walk(module.tree):
        if isinstance(node, ast.Import):
            found |= {alias.name for alias in node.names if alias.name in index}
        elif isinstance(node, ast.ImportFrom) and not node.level and node.module:
            if node.module in index:
                found.add(node.module)
            found |= {f"{node.module}.{alias.name}" for alias in node.names} & index.keys()
    return found


def _is_class_member(hierarchy: rename_scopes.Hierarchy, binding: rename_scopes.Binding) -> bool:
    """Whether the binding is a member of a repo class: a method, a class attribute or a field."""
    owner = rename_scopes.Binding(binding.module, binding.scope[:-1], binding.scope[-1]) if binding.scope else None
    return binding.holder < 0 and hierarchy.is_class(owner)


def _modules_spelling_members(
    index: dict[str, rename_scopes.PyModule], resolved: list[tuple[int, rename_scopes.Binding]]
) -> set[str]:
    """The modules that spell a renamed class member's old name as an attribute, a call keyword or a class pattern's
    keyword: an instance reaches a module that imports nothing from the member's module."""
    hierarchy = rename_scopes.Hierarchy(index)
    spellings = {binding.name for _, binding in resolved if _is_class_member(hierarchy, binding)}
    if not spellings:
        return set()
    return {
        name
        for name, module in index.items()
        if any(
            (isinstance(node, ast.Attribute) and node.attr in spellings)
            or (isinstance(node, ast.keyword) and node.arg in spellings)
            or (isinstance(node, ast.MatchClass) and not spellings.isdisjoint(node.kwd_attrs))
            for node in ast.walk(module.tree)
        )
    }


def _compared_modules(
    before_index: dict[str, rename_scopes.PyModule],
    after_index: dict[str, rename_scopes.PyModule],
    rmap: rename_map.RenameMap,
    changed: frozenset[str],
    resolved: list[tuple[int, rename_scopes.Binding]],
) -> list[tuple[str, str]]:
    """(before module, after module) of every changed .py module, every module that imports, directly or not, a module
    declaring a renamed object, and every module that spells a renamed member's old name; a files[] entry pairs its
    before module with its after module; a module on one side only is paired with "". Sorted."""
    moves = _module_moves(rmap)
    declaring = {binding.module for _, binding in resolved} | (moves.keys() & before_index.keys())
    importers: dict[str, set[str]] = {}
    for name, module in before_index.items():
        for imported in _imported_modules(before_index, module):
            importers.setdefault(imported, set()).add(name)
    reached = set(declaring)
    pending = sorted(declaring)
    while pending:
        for importer in sorted(importers.get(pending.pop(), set())):
            if importer not in reached:
                reached.add(importer)
                pending.append(importer)
    after_of = {**{m: m for m in before_index}, **moves}
    before_of = {to: m for m, to in moves.items()}
    pairs: set[tuple[str, str]] = set()
    for path in changed:
        if not path.endswith(".py"):
            continue
        module = rename_scopes.module_of_path(path)
        if module in moves:
            pairs.add((module, moves[module]))
        elif module in before_of:
            pairs.add((before_of[module], module))
        else:
            pairs.add((module if module in before_index else "", module if module in after_index else ""))
    for module in reached | _modules_spelling_members(before_index, resolved):
        target = after_of[module]
        pairs.add((module, target if target in after_index else ""))
    return sorted(pairs)


def _first_difference(old: list[tuple[str, str]], new: list[tuple[str, str]]) -> str:
    """The first differing top-level statement's label (the after side's when it has one): "" when equal."""
    for k in range(max(len(old), len(new))):
        if k >= len(old) or k >= len(new) or old[k][1] != new[k][1]:
            return new[k][0] if k < len(new) else old[k][0]
    return ""


def _canonical_forms(
    index: dict[str, rename_scopes.PyModule],
    modules: list[str],
    spellings: dict[rename_scopes.Binding, str],
    moves: dict[str, str],
    *,
    objects: dict[str, str] | None = None,
    paths: Mapping[tuple[str, int, int], str] | None = None,
) -> dict[str, list[tuple[str, str]]]:
    """Each module's top-level statements as (label, ast.dump) with docstrings removed (kept in a module whose code
    reads them) and every binding and reference rewritten to its symbolic key under spellings; objects maps a
    top-level object's key <module>:<name> to the key it is written as (a move's object at its new home), and
    <importer>|<module> to the module a reference to <module> in <importer> is written as; paths maps the
    (module, line, column) of each path expression the path rule evaluated to the repository path it names, written
    as __repo_path__("<target>").
    Every module's rewrites are computed before any tree is changed, since resolving one module's references reads
    other modules' trees."""
    hierarchy = rename_scopes.Hierarchy(index)
    rewrites = {
        module: _Rewrites(index, module, spellings, moves, hierarchy, objects or {}).collect() for module in modules
    }
    forms: dict[str, list[tuple[str, str]]] = {}
    for module in modules:
        tree = index[module].tree
        keeps_docstrings = reads_docstrings(tree)
        labels = statement_labels(tree.body if keeps_docstrings else without_docstring(tree.body))
        for node, field, text in rewrites[module]:
            setattr(node, field, text)
        if at := {(line, col): target for (m, line, col), target in (paths or {}).items() if m == module}:
            _PathCalls(at).visit(tree)
        if not keeps_docstrings:
            remove_docstrings(tree)
        dumps = [ast.dump(statement, include_attributes=False) for statement in tree.body]
        forms[module] = list(zip(labels, dumps, strict=True))
    return forms


# The call forms and attributes of a path expression (rename_paths' table): at a position the path rule names, the
# outermost node of these forms is the expression, so a call holding it (str(p).endswith(…)) keeps its own text.
PATH_CALLS = frozenset({"abspath", "realpath", "normpath", "fspath", "dirname", "join", "resolve", "absolute"})
PATH_CALLS |= frozenset({"joinpath", "str", "Path"})


def _is_path_form(node: ast.expr) -> bool:
    match node:
        case ast.Name() | ast.BinOp(op=ast.Div()):
            return True
        case ast.Attribute(attr="__file__" | "parent"):
            return True
        case ast.Subscript(value=ast.Attribute(attr="parents")):
            return True
        case ast.Call(func=ast.Name(id=name)) | ast.Call(func=ast.Attribute(attr=name)):
            return name in PATH_CALLS
    return False


class _PathCalls(ast.NodeTransformer):
    """Each path expression at a position of at replaced by __repo_path__("<target>")."""

    def __init__(self, at: dict[tuple[int, int], str]) -> None:
        self.at = at

    def visit(self, node: ast.AST) -> ast.AST:
        if isinstance(node, ast.expr) and _is_path_form(node):
            target = self.at.get((node.lineno, node.col_offset))
            if target is not None:
                return ast.Call(ast.Name("__repo_path__", ast.Load()), [ast.Constant(target)], [])
        return self.generic_visit(node)


def without_docstring(body: list[ast.stmt]) -> list[ast.stmt]:
    first = body[0] if body else None
    is_docstring = (
        isinstance(first, ast.Expr) and isinstance(first.value, ast.Constant) and isinstance(first.value.value, str)
    )
    return body[1:] if is_docstring else body


def statement_labels(body: list[ast.stmt]) -> list[str]:
    return [
        s.name if isinstance(s, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)) else f"statement {k}"
        for k, s in enumerate(body, 1)
    ]


DOCSTRING_READERS = frozenset({"__doc__", "getdoc", "shortDescription"})


def reads_docstrings(tree: ast.Module) -> bool:
    """Whether the module's code names __doc__, getdoc (inspect.getdoc) or shortDescription (unittest's verbose
    output), as a name or an attribute: its docstrings are then values the program reads."""
    return any(
        (isinstance(node, ast.Name) and node.id in DOCSTRING_READERS)
        or (isinstance(node, ast.Attribute) and node.attr in DOCSTRING_READERS)
        for node in ast.walk(tree)
    )


# The words that make a comment a directive Python or a tool reads: the Python tools' markers below, plus the
# suppression grammar's git grep patterns (gate/runner/suppressions.py PREFILTER) but Go's "line ", which in a Python
# comment is prose.
DIRECTIVE_WORDS = ("noqa", "type:", "pragma", "fmt:", "isort:", "ruff:", "mypy:", "pyright:")
CODING_COMMENT = re.compile(r"^[ \t\f]*#.*?coding[:=][ \t]*[-\w.]+", re.ASCII)


def directive_comments(text: str) -> list[str]:
    """The module's comments Python or a tool reads, in order: a #! comment on line 1, a coding comment (PEP 263) on
    line 1 or 2, and every comment holding a directive word or a suppression pattern."""
    words = DIRECTIVE_WORDS + tuple(w for w in suppressions.PREFILTER if w != "line ")
    lines = text.split("\n")  # as tokenize counts lines; str.splitlines also splits on U+2028 and a form feed
    found: list[str] = []
    for token in tokenize.generate_tokens(io.StringIO(text).readline):
        if token.type != tokenize.COMMENT:
            continue
        line, column = token.start
        is_shebang = line == 1 and column == 0 and token.string.startswith("#!")
        is_coding = line <= 2 and CODING_COMMENT.match(lines[line - 1]) is not None
        held = any(w in token.string for w in words) or suppressions.NOQA.search(token.string) is not None
        if is_shebang or is_coding or held:
            found.append(token.string)
    return found


def _directive_comment_difference(before: str, after: str, rmap: rename_map.RenameMap) -> str:
    """The first directive comment the rename changed beyond renaming: "" when both sides hold the
    same number and each pair is equal or passes the token rule with the text outside the runs equal byte for byte."""
    pairs = rename_pairing.rename_pairs(rmap)
    old, new = directive_comments(before), directive_comments(after)
    for k in range(max(len(old), len(new))):
        if k >= len(old) or k >= len(new):
            return f"directive comment {k + 1}"
        if old[k] == new[k]:
            continue
        _, renamed = rename_pairing.token_rule(old[k], new[k], pairs)
        if not renamed or _outside_runs(old[k]) != _outside_runs(new[k]):
            return f"directive comment {k + 1}"
    return ""


def _outside_runs(comment: str) -> list[str]:
    """The comment's text between its identifier runs, before the first and after the last, byte for byte."""
    _, between = rename_pairing.split_identifier_runs(comment)
    return [comment[span.start : span.end] for span in between]


def remove_docstrings(tree: ast.Module) -> None:
    """The first statement of the module's, every class's and every function's body when it is a string constant."""
    for node in ast.walk(tree):
        if isinstance(node, (ast.Module, ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)):
            node.body = without_docstring(node.body)


class _Rewrites:
    """One module's rewrites to symbolic keys: (node, field, key) for every name, resolved or unresolved attribute,
    def and class name, parameter, import, global and except name, and every keyword the map renames, a class
    pattern's too."""

    def __init__(
        self,
        index: dict[str, rename_scopes.PyModule],
        module: str,
        spellings: dict[rename_scopes.Binding, str],
        moves: dict[str, str],
        hierarchy: rename_scopes.Hierarchy,
        objects: dict[str, str],
    ) -> None:
        self.index = index
        self.module = module
        self.spellings = spellings
        self.moves = moves
        self.objects = objects
        self.hierarchy = hierarchy
        self.found: list[tuple[ast.AST, str, str]] = []
        # A renamed member's old spelling → its new one: an unresolved ?.m and a replace(…, m=…) rename with it.
        self.members = {b.name: to for b, to in spellings.items() if _is_class_member(hierarchy, b)}

    def key(self, reference: rename_scopes.Reference) -> str:
        match reference:
            case rename_scopes.Binding(scope=(), holder=holder) if holder > 0 and (
                own := rename_scopes.statement_scope_key(self.index[reference.module], reference)
            ):
                return own
            case rename_scopes.Binding():
                module, _, rest = rename_scopes.binding_key(self.index, reference, self.spellings).partition(":")
                top = re.split(r"[.#]", rest, maxsplit=1)[0]  # the top-level object a member or a local lies in
                if (moved := self.objects.get(f"{module}:{top}")) is not None:
                    return f"{moved}{rest[len(top) :]}"
                return f"{self.moves.get(module, module)}:{rest}"
            case rename_scopes.RepoModule():
                # a module reference one importer switches to another module (an import's alias kept)
                switched = self.objects.get(f"{self.module}|{reference.module}")
                return switched if switched is not None else self.moves.get(reference.module, reference.module)
            case rename_scopes.Unresolved(spelling=spelling, kind="attribute"):
                return self.members.get(spelling, spelling)
            case rename_scopes.Unresolved(spelling=spelling, kind="external", source=source) if (
                spelling not in PATH_CALLS  # _PathCalls, which reads the tree after this rewrite, knows them by name
                or source not in (f"os.{spelling}", f"os.path.{spelling}", f"pathlib.{spelling}")
            ):
                return f"{spelling}<{self.dotted(source)}>"  # the same spelling may be another import elsewhere
            case rename_scopes.Unresolved(spelling=spelling):
                return spelling

    def collect(self) -> list[tuple[ast.AST, str, str]]:
        refs = rename_scopes.references(self.index, self.module, self.hierarchy)
        variables = self.comprehension_keys(refs)
        either = self.hierarchy.either(self.module)
        for node, reference in refs.items():
            key = variables.get(node) or self.key(reference)
            if node in either:
                key = f"{key} or {self.key(either[node])}"
            self.found.append((node, "id" if isinstance(node, ast.Name) else "attr", key))
        for statement in self.index[self.module].tree.body:
            self.walk(statement, (), "module")
        imports = rename_repo.external_imports(self.index, self.index[self.module].tree)
        for node in ast.walk(self.index[self.module].tree):
            if isinstance(node, ast.Call):
                is_replace = rename_repo.qualified_name(node.func, imports) == "dataclasses.replace" or (
                    isinstance(node.func, ast.Attribute) and node.func.attr == "_replace"
                )
                self.keywords(node, refs, is_replace)
            elif isinstance(node, ast.MatchClass):
                node.kwd_attrs = [self.pattern_keyword(refs.get(node.cls), name) for name in node.kwd_attrs]
        return self.found

    def comprehension_keys(self, refs: dict[ast.expr, rename_scopes.Reference]) -> dict[ast.expr, str]:
        """The key of each variable of a list, set or dict comprehension outside every def and class, which the symbol
        table counts among the module's names (PEP 709): #<name>@<k> within its top-level statement, as a lambda's
        own name, k the comprehension's place there. The first iterable is read outside it, and what := binds in it is
        the module's."""
        keys: dict[ast.expr, str] = {}
        for statement in self.index[self.module].tree.body:
            inside: list[ast.AST] = [statement]
            place = 0
            while inside:  # outer comprehensions before the ones in them, whose own variables hide theirs
                node = inside.pop(0)
                inside += ast.iter_child_nodes(node)
                if not isinstance(node, (ast.ListComp, ast.SetComp, ast.DictComp)):
                    continue
                place += 1
                targets = [n for g in node.generators for n in ast.walk(g.target) if isinstance(n, ast.Name)]
                own = {n.id for n in targets if isinstance(n.ctx, ast.Store)}
                outside = set(ast.walk(node.generators[0].iter))
                for name in ast.walk(node):
                    if isinstance(name, ast.Name) and name.id in own and name not in outside:
                        variable = rename_scopes.Binding(self.module, (), name.id)
                        if refs.get(name) == variable:
                            keys[name] = f"#{self.spellings.get(variable, name.id)}@comprehension {place}"
        return keys

    def pattern_keyword(self, cls: rename_scopes.Reference | None, name: str) -> str:
        """A class pattern's keyword, which reads the attribute name: the member of the repo class cls resolves to; of
        any other class (an untyped one, a base that lacks it, object) an unresolved ?.name, renamed with the member."""
        member = (
            self.hierarchy.lookup(cls, name)
            if isinstance(cls, rename_scopes.Binding) and self.hierarchy.is_class(cls)
            else None
        )
        return self.spellings.get(member, name) if member else self.members.get(name, name)

    def bound(self, path: tuple[str, ...], kind: str, name: str) -> rename_scopes.Binding:
        """The binding a name has in the scope at path: kind "function" (a def's own scope), "class" or "module"."""
        if kind == "function":
            return rename_scopes.Binding(self.module, path, name, 0)
        return rename_scopes.Binding(self.module, path, name)

    def walk(self, node: ast.AST, path: tuple[str, ...], kind: str) -> None:
        match node:
            case ast.FunctionDef() | ast.AsyncFunctionDef() | ast.ClassDef():
                self.found.append((node, "name", self.key(rename_scopes.Binding(self.module, path, node.name))))
                inner = (*path, node.name)
                if not isinstance(node, ast.ClassDef):
                    arguments = node.args
                    for argument in (
                        *arguments.posonlyargs,
                        *arguments.args,
                        arguments.vararg,
                        *arguments.kwonlyargs,
                        arguments.kwarg,
                    ):
                        if argument is not None:
                            self.found.append((argument, "arg", self.key(self.bound(inner, "function", argument.arg))))
                for child in ast.iter_child_nodes(node):
                    self.walk(child, inner, "class" if isinstance(node, ast.ClassDef) else "function")
                return
            case ast.Lambda():
                return  # a lambda's parameters keep their spelling (a lambda parameter is never renamed)
            case ast.Import():
                for alias in node.names:
                    self.found.append((alias, "name", self.dotted(alias.name)))
                self.aliases(node, path, kind)
            case ast.ImportFrom():
                self.from_import(node)
                self.aliases(node, path, kind)
            case ast.Global():
                node.names = [self.key(rename_scopes.Binding(self.module, (), name)) for name in node.names]
            case ast.ExceptHandler(name=str(name)):
                self.found.append((node, "name", self.key(self.bound(path, kind, name))))
        for child in ast.iter_child_nodes(node):
            self.walk(child, path, kind)

    def aliases(self, node: ast.Import | ast.ImportFrom, path: tuple[str, ...], kind: str) -> None:
        """Each `as` name of an import spelled as the map renames its binding, so an alias renamed in place compares
        equal and every use of it is judged by its reference."""
        for alias in node.names:
            if alias.asname:
                own = self.bound(path, kind, alias.asname)
                self.found.append((alias, "asname", self.spellings.get(own, alias.asname)))

    def dotted(self, name: str) -> str:
        """An imported module's dotted name, moved when a files[] entry moves it or a package prefix of it."""
        for module, target in self.moves.items():
            if name == module or name.startswith(module + "."):
                return target + name[len(module) :]
        return name

    def from_import(self, node: ast.ImportFrom) -> None:
        if node.level or not node.module:
            return
        base = node.module
        self.found.append((node, "module", self.dotted(base)))
        for alias in node.names:
            if f"{base}.{alias.name}" in self.index:
                self.found.append((alias, "name", self.dotted(f"{base}.{alias.name}").rpartition(".")[2]))
            else:
                to = self.spellings.get(rename_scopes.Binding(base, (), alias.name), alias.name)
                own = rename_scopes.Binding(self.module, (), alias.name)
                if to != alias.name and not alias.asname and self._taken(own, to):
                    continue  # the importer's own name of that spelling: not a rename, so the import differs
                self.found.append((alias, "name", to))

    def reimported(self, callee: rename_scopes.Reference | None) -> tuple[rename_scopes.Reference | None, bool]:
        """The object a module's own from-import binds the name to, through any number of modules, and
        whether each module binds the name by that import alone: a keyword of an uncertain callee differs either way."""
        seen: set[rename_scopes.Binding] = set()
        is_certain = True
        while (
            isinstance(callee, rename_scopes.Binding)
            and callee not in seen
            and (target := self.hierarchy._reexported(callee))
        ):
            seen.add(callee)
            is_certain = (
                is_certain
                and rename_scopes.reimport_targets(self.index, self.index[callee.module]).get(callee.name) == target
            )
            callee = target
        return callee, is_certain

    def _taken(self, own: rename_scopes.Binding, to: str) -> bool:
        return rename_scopes.spelled_again(self.index[self.module], own, to, self.spellings)

    def keywords(self, call: ast.Call, refs: dict[ast.expr, rename_scopes.Reference], is_replace: bool) -> None:
        """A keyword the map renames: a parameter of the function the callee resolves to; a field (or an __init__
        parameter) of the class it resolves to; a renamed member's old spelling in a call is_replace marks, one to
        dataclasses.replace through the module's imports or to an attribute ._replace: any other
        callee spelled replace keeps its keywords."""
        callee, is_certain = self.reimported(refs.get(call.func))
        for argument in call.keywords:
            if argument.arg is None:
                continue
            to = ""
            if is_replace:
                to = self.members.get(argument.arg, "")
            if not to and isinstance(callee, rename_scopes.Binding) and self.hierarchy.is_class(callee):
                member = self.hierarchy.lookup(callee, argument.arg)
                init = self.hierarchy.lookup(callee, "__init__")
                to = self.spellings.get(member, "") if member else ""
                if not to and init is not None:
                    to = self.spellings.get(
                        rename_scopes.Binding(init.module, (*init.scope, init.name), argument.arg, 0), ""
                    )
            elif not to and isinstance(callee, rename_scopes.Binding) and callee.holder < 0:
                to = self.spellings.get(
                    rename_scopes.Binding(callee.module, (*callee.scope, callee.name), argument.arg, 0), ""
                )
            if to:
                self.found.append((argument, "arg", to if is_certain else f"{argument.arg} or {to}"))


# The new-name refusal by scope, rules 1-4, for Python (symtable scopes, Python's own rules): over the before side
# with the whole map applied, so a swap or a chain is judged on its result. Class members are rename_members'.


def scope_refusals(
    index: dict[str, rename_scopes.PyModule],
    rmap: rename_map.RenameMap,
    resolved: list[tuple[int, rename_scopes.Binding]],
) -> list[str]:
    """Every resolved entry that is not a class member: refused where its new spelling N is bound, under the map, by
    another object in its own scope (rule 1), in a function, lambda or generator scope inside it (rule 2), in an
    enclosing function scope or the module scope with its imports (rule 3), or is a builtin (rule 4)."""
    spellings = {binding: rmap.py[i].to for i, binding in resolved}
    hierarchy = rename_scopes.Hierarchy(index)
    refused: list[str] = []
    for i, binding in resolved:
        owner = rename_scopes.Binding(binding.module, binding.scope[:-1], binding.scope[-1]) if binding.scope else None
        if binding.holder < 0 and owner is not None and hierarchy.is_class(owner):
            continue
        new = spellings[binding]
        module = index[binding.module]
        key = rename_scopes.binding_key(index, binding, {})
        scopes = _scope_chain(module, binding)
        if scopes is None:
            continue
        own, inside, enclosing = scopes
        for relation, tables in ((SAME_SCOPE, [own]), (INSIDE_SCOPE, inside), (ENCLOSING_SCOPE, enclosing)):
            line = _declared(module, tables, new, binding, spellings)
            if line:
                refused.append(f'py[{i}]: "{new}" is declared at {module.path}:{line} {relation} {key}')
        if hasattr(builtins, new):
            refused.append(f'py[{i}]: "{new}" is predeclared')
    return refused


type _ScopedTable = tuple[symtable.SymbolTable, tuple[str, ...], int]


def _scope_chain(
    module: rename_scopes.PyModule, binding: rename_scopes.Binding
) -> tuple[_ScopedTable, list[_ScopedTable], list[_ScopedTable]] | None:
    """The binding's own scope, the function scopes inside it (through classes, which do not enclose), and the scopes
    enclosing it (functions and the module; classes do not enclose), each with its scope path and holder."""
    function = rename_scopes.symbol_table_at(module.table, binding.scope)
    if function is None:
        return None
    if binding.holder > 0:
        own: _ScopedTable = (rename_scopes.binding_scopes(function)[binding.holder], binding.scope, binding.holder)
    else:
        own = (function, binding.scope, 0 if binding.scope else -1)
    inside: list[_ScopedTable] = []
    pending = [(c, binding.scope) for c in own[0].get_children()]
    while pending:
        table, path = pending.pop()
        kind = table.get_type()
        named = table.get_name() not in rename_scopes.CHILD_SCOPE_NAMES and kind in rename_scopes.DEFINITION_SCOPE_TYPES
        inner = (*path, table.get_name()) if named else path
        if kind == symtable.SymbolTableType.FUNCTION:
            inside.append((table, inner, 0 if named else 1))
        elif kind == symtable.SymbolTableType.TYPE_PARAMETERS:
            inside.append((table, inner, -1))
        pending.extend((c, inner) for c in table.get_children())
    enclosing: list[_ScopedTable] = []
    if binding.holder > 0:
        enclosing.append((function, binding.scope, 0))
    for k in range(len(binding.scope) - 1, -1, -1):
        table = rename_scopes.symbol_table_at(module.table, binding.scope[:k])
        if table is None:
            continue
        # a generic def's or class's type parameters enclose it, its methods included (a class does not)
        enclosing.extend(
            (t, binding.scope[:k], -1) for t in rename_scopes.type_parameter_scopes(table, binding.scope[k])[:1]
        )
        if table.get_type() != symtable.SymbolTableType.CLASS:
            enclosing.append((table, binding.scope[:k], 0 if k else -1))
    return own, inside, enclosing


def _declared(
    module: rename_scopes.PyModule,
    tables: list[_ScopedTable],
    new: str,
    binding: rename_scopes.Binding,
    spellings: dict[rename_scopes.Binding, str],
) -> int:
    """The line of the first object other than binding that one of the tables binds and the map spells new; 0 when
    none."""
    for table, path, holder in tables:
        for symbol in table.get_symbols():
            name = symbol.get_name()
            children = rename_scopes.named_children(table, name)
            if not (symbol.is_assigned() or symbol.is_imported() or symbol.is_parameter() or children):
                continue
            if holder < 0 or children:
                other = rename_scopes.Binding(module.module, path, name)
            elif table.get_name() in rename_scopes.CHILD_SCOPE_NAMES:
                other = rename_scopes.Binding(module.module, path, name, max(holder, 1))
            else:
                other = rename_scopes.Binding(module.module, path, name, 0)
            if spellings.get(other, name) != new or (other.module, other.scope, other.name) == (
                binding.module,
                binding.scope,
                binding.name,
            ):
                continue
            return children[0].get_lineno() if children else _binding_line(module.tree, table, name)
    return 0


def _binding_line(tree: ast.Module, table: symtable.SymbolTable, name: str) -> int:
    """The line of the first statement that binds name at or after the scope's first line (the scope's own line when
    none is found)."""
    start = table.get_lineno()
    lines = []
    for node in ast.walk(tree):
        line = getattr(node, "lineno", 0)
        if line < start:
            continue
        stored = isinstance(node, ast.Name) and node.id == name and isinstance(node.ctx, ast.Store)
        imported = isinstance(node, (ast.Import, ast.ImportFrom)) and any(
            (a.asname or a.name.partition(".")[0]) == name for a in node.names
        )
        if stored or imported or (isinstance(node, ast.arg) and node.arg == name):
            lines.append(line)
    return min(lines) if lines else start


# The command line: `python3.15 -I -B <proof-worktree>/gate/bench/renamecheck.py <map.json>
# <before-rev> [<after-rev>]` with the repo under test as the working directory. The after side is <after-rev>, or the
# work tree when it is absent. The adapter is git: rev-parse, diff --name-only --no-renames -z, ls-tree or ls-files -z,
# and show; no worktree (Python needs no build). Every line is printed with "renamecheck: ": the refusals then
# "refused" (exit 2), the differences (exit 1), else the linked, checked and read lines and the counts (exit 0). A
# revision that names no commit or a git failure prints on stderr with exit 2, as any other exception does.

USAGE = "usage: renamecheck.py <map.json> <before-rev> [<after-rev>]"
MAP_NOT_IN_COMMIT_REFUSAL = "the map is not in the commit"
GIT_TIMEOUT_S = 60.0
ABSENT_MODE = "000000"  # git's mode of a path a side does not have
REPLACEMENT_CHARACTER = "\ufffd"  # what a byte that is not UTF-8 decodes to


class GitFailure(Exception):
    """A git command that failed: exit 2, its first line of output on stderr."""


def _git(repo: str, *args: str) -> str:
    """git's stdout in repo, run in a session of its own with its output in files; a failure is a GitFailure."""
    result = gorun.run(["git", *args], cwd=repo, timeout_s=GIT_TIMEOUT_S)
    if result.exit != 0 or result.timed_out:
        reason = "killed by the wall clock" if result.timed_out else f"exit {result.exit}"
        first = (result.stderr.strip().splitlines() or result.stdout.strip().splitlines() or [""])[0]
        raise GitFailure(f"git {args[0]} {' '.join(args[1:])}: {reason}: {first}")
    return result.stdout


def _git_paths(repo: str, *args: str) -> list[str]:
    """The NUL-separated paths git prints, sorted."""
    return sorted(p for p in _git(repo, *args).split("\0") if p)


def _changed_paths(repo: str, before: str, after: str) -> frozenset[str]:
    """Every path git diff names between the sides (renames off, both sides' names); for the work tree, its
    untracked files that are not ignored too."""
    changed = _git_paths(repo, "diff", "--name-only", "--no-renames", "-z", before, *([after] if after else []))
    if not after:
        changed += _git_paths(repo, "ls-files", "-z", "--others", "--exclude-standard")
    return frozenset(changed)


def _mode_refusals(repo: str, before: str, after: str) -> list[str]:
    """Every path on both sides whose git mode differs (an exec bit, a symlink), in path order: the texts alone do not
    show it. An added or deleted path has one mode, 000000 on the other side."""
    fields = _git(repo, "diff", "--raw", "--no-renames", "-z", before, *([after] if after else [])).split("\0")
    modes = {path: meta.lstrip(":").split(" ")[:2] for meta, path in zip(fields[::2], fields[1::2], strict=False)}
    return [
        f"{path}: its mode changed ({old} → {new}); a rename never changes one"
        for path, (old, new) in sorted(modes.items())
        if old != new and ABSENT_MODE not in (old, new)
    ]


def _side_texts(repo: str, rev: str, changed: frozenset[str], *, every_text: bool = False) -> dict[str, str]:
    """Every tracked .py file and every changed path present at rev (git show), or in the work tree when rev is "";
    with every_text (the after side, which the leftover scan reads), every other tracked file too, except one whose
    bytes are not UTF-8 text: it cannot hold a spelling a person reads, and it is listed nowhere."""
    if rev:
        tracked = set(_git_paths(repo, "ls-tree", "-r", "-z", "--name-only", rev))
        texts = {}
        for path in sorted(tracked):
            if path.endswith(".py") or path in changed:
                texts[path] = _git(repo, "show", f"{rev}:{path}")
            elif every_text and REPLACEMENT_CHARACTER not in (text := _git(repo, "show", f"{rev}:{path}")):
                texts[path] = text  # git's output was decoded with replacement: U+FFFD marks bytes that are not UTF-8
        return texts
    tracked = set(_git_paths(repo, "ls-files", "-z"))
    texts = {}
    for path in sorted(tracked | changed):
        full = os.path.join(repo, *path.split("/"))
        if not (path.endswith(".py") or path in changed or every_text) or not os.path.isfile(full):
            continue
        with open(full, "rb") as f:
            data = f.read()
        if path.endswith(".py") or path in changed:
            texts[path] = data.decode("utf-8", errors="replace")
            continue
        try:
            texts[path] = data.decode("utf-8")
        except UnicodeDecodeError:
            continue
    return texts


def _load_after_map(
    repo: str, map_path: str, before: str, after: str, changed: frozenset[str]
) -> tuple[rename_map.RenameMap | None, list[str]]:
    """The map read from the after side and loaded; the refusals are its own error (the loader's MapError) and "the map
    is not in the commit" when the after side does not add it: absent there, present at before, or not among the changed
    paths."""
    data: bytes | None = None
    if not after:
        full = os.path.join(repo, *map_path.split("/"))
        if os.path.isfile(full):
            with open(full, "rb") as f:
                data = f.read()
    elif _git_paths(repo, "ls-tree", "-z", "--name-only", after, "--", map_path):
        data = _git(repo, "show", f"{after}:{map_path}").encode("utf-8")
    rmap: rename_map.RenameMap | None = None
    refused: list[str] = []
    if data is not None:
        try:
            rmap = rename_map.load_map(map_path, data)
        except rename_map.MapError as e:
            refused.append(str(e))
    at_before = _git_paths(repo, "ls-tree", "-z", "--name-only", before, "--", map_path)
    if data is None or at_before or map_path not in changed:
        refused.append(MAP_NOT_IN_COMMIT_REFUSAL)
    return rmap, refused


def rename_verdict(repo: str, map_path: str, before: str, after: str) -> Verdict:
    """Both revisions verified, the map loaded from the after side, and, when it loads, the after side adds it and no
    path's mode changes (a symlink's text is its target's path, so nothing of it is compared), the two sides compared
    under it."""
    for rev in (before, after):
        if rev:
            _git(repo, "rev-parse", "--verify", f"{rev}^{{commit}}")
    changed = _changed_paths(repo, before, after)
    rmap, refused = _load_after_map(repo, map_path, before, after, changed)
    refused += _mode_refusals(repo, before, after)
    if refused or rmap is None:
        return Verdict(tuple(refused), (), (), (), 0, 0, 0)
    before_texts = _side_texts(repo, before, changed)
    after_texts = _side_texts(repo, after, changed, every_text=True)
    if rename_map.map_group(rmap) != "re-anchor":
        verdict = compare_group(before_texts, after_texts, rmap, changed)
    else:
        try:
            pairs, after_ids = reanchor_inputs(repo, before, after)
        except testlist.Failure as e:
            return Verdict((f"re-anchor: {e}",), (), (), (), 0, 0, 0, group="re-anchor")
        verdict = compare_group(before_texts, after_texts, rmap, changed, reanchor_pairs=pairs, after_py_ids=after_ids)
    if rmap.schema < 2 or verdict.refused:
        return verdict
    return _with_rows(repo, before, after, rmap, verdict)


def moved_modules(rmap: rename_map.RenameMap) -> list[tuple[str, str]]:
    """Each moved module p → p' whose rows the proof reads, in the map's order: a .py files pair across directories,
    and each Python moves entry's from path → to path when its to module is a test module, created or not. A module a
    moves entry copies or moves helpers into that is no test module (a support_<topic>.py one) runs in no pytests row
    by design, so its rows are not compared with its from module's; the floors still count every scope's files."""
    moved = [
        (entry.from_, entry.to)
        for entry in rmap.files
        if entry.from_.endswith(".py") and posixpath.dirname(entry.from_) != posixpath.dirname(entry.to)
    ]
    for move in rmap.moves:
        if not (rename_map.is_py_module(move.from_) and rename_map.is_py_module(move.to)):
            continue
        if rename_map.is_test_module(move.to):
            moved.append((move.from_.replace(".", "/") + ".py", move.to.replace(".", "/") + ".py"))
    return moved


def _with_rows(repo: str, before: str, after: str, rmap: rename_map.RenameMap, verdict: Verdict) -> Verdict:
    """The verdict with §3.7 added: the rows that run each moved module (printed, and a difference when a side's
    kinds differ or two rows of a kind run it), and the pytests and proofs floors the commit moves. A side without
    gate/registry.json has no rows to read, so the verdict comes back refused for it, whatever earlier check passed:
    the rows and floors are never skipped under a verdict that reads as judged."""
    before_tracked = _git_paths(repo, "ls-tree", "-r", "-z", "--name-only", before)
    if after:
        after_tracked = _git_paths(repo, "ls-tree", "-r", "-z", "--name-only", after)
    else:
        listed = set(_git_paths(repo, "ls-files", "-z")) | set(
            _git_paths(repo, "ls-files", "-z", "--others", "--exclude-standard")
        )
        after_tracked = sorted(p for p in listed if os.path.isfile(os.path.join(repo, *p.split("/"))))
    reg_before = _text_at(repo, before, rename_map.REGISTRY_FILE)
    reg_after = _text_at(repo, after, rename_map.REGISTRY_FILE)
    missing = [
        f"{rename_map.REGISTRY_FILE} is missing at {side} ({rev or 'the work tree'}); the rows are not judged"
        for side, rev, text in (("before", before, reg_before), ("after", after, reg_after))
        if text is None
    ]
    if reg_before is None or reg_after is None:
        return dataclasses.replace(verdict, refused=(*verdict.refused, *missing))
    law_before = _text_at(repo, before, rename_map.LAW_FILE) or ""
    printed: list[str] = []
    differ: list[str] = []
    for old, new in moved_modules(rmap):
        # one pair per call: two test moves out of one module share their from path
        pair_printed, pair_differ = rename_rows.runner_rows(
            reg_before, reg_after, before_tracked, after_tracked, {old: new}
        )
        printed += pair_printed
        differ += pair_differ
    differ += rename_rows.floor_differences(reg_before, reg_after, law_before, before_tracked, after_tracked, rmap)
    return dataclasses.replace(verdict, differ=(*verdict.differ, *differ), rows=(*verdict.rows, *printed))


def _text_at(repo: str, rev: str, path: str) -> str | None:
    """A path's text at rev (the work tree when rev is ""); None when the side has no such file, so an absent file is
    never read as an empty one."""
    if not rev:
        full = os.path.join(repo, *path.split("/"))
        if not os.path.isfile(full):
            return None
        with open(full, "rb") as f:
            return f.read().decode("utf-8", errors="replace")
    if not _git_paths(repo, "ls-tree", "-z", "--name-only", rev, "--", path):
        return None
    return _git(repo, "show", f"{rev}:{path}")


def committed_python_maps(repo: str, rev: str) -> list[tuple[str, str, rename_map.RenameMap]]:
    """Every schema-2 map tracked at rev that names a Python test, as (the commit that adds it, its path, the map), in
    commit order: the maps whose id pairs a re-anchor may name."""
    directory = next(row.dir for row in rename_map.MAP_DIRS if row.schema == 2)
    log = _git(repo, "log", "--reverse", "--diff-filter=A", "--format=@%H", "--name-only", rev, "--", directory)
    found: list[tuple[str, str, rename_map.RenameMap]] = []
    commit = ""
    for line in log.splitlines():
        if line.startswith("@"):
            commit = line[1:]
        elif line and rename_others.is_map_path(line) and _git_paths(repo, "ls-tree", "-z", "--name-only", rev, line):
            rmap = rename_map.load_map(line, _git(repo, "show", f"{rev}:{line}").encode("utf-8"))
            if _names_python_tests(rmap):
                found.append((commit, line, rmap))
    return found


def _names_python_tests(rmap: rename_map.RenameMap) -> bool:
    return bool(
        rmap.py
        or any(f.from_.endswith(".py") for f in rmap.files)
        or any(rename_map.is_py_module(m.from_) for m in rmap.moves)
        or any(e.id.startswith("py:") for e in (*rmap.removed, *rmap.changed))
    )


def reanchor_inputs(repo: str, before: str, after: str) -> tuple[dict[str, frozenset[str]], frozenset[str]]:
    """A re-anchor's pairs and the Python test ids at its after side: testlist.id_map_of over the Python maps
    committed by before, each step from the same before ids (the Python ids at the parent of the first such map's
    commit), paired by rename_nets.reanchor_pairs; the ids listed in a worktree of each revision (the work tree itself
    for an after side of ""). A listing or an id map that fails is a testlist.Failure."""
    maps = committed_python_maps(repo, before)
    with mutate.Worktrees() as trees:
        after_ids = frozenset(testlist.py_ids(trees.at(after, ()) if after else repo, after or "the work tree"))
        if not maps:
            return {}, after_ids
        base = f"{maps[0][0]}^"
        before_ids = testlist.py_ids(trees.at(base, ()), base)
    entries = [(path, rmap) for _, path, rmap in maps]
    steps = [testlist.id_map_of(entries[: k + 1], before_ids, before_rev=base) for k in range(len(entries))]
    return rename_nets.reanchor_pairs(steps), after_ids


def verdict_lines(verdict: Verdict) -> tuple[int, list[str]]:
    """The exit code and the lines of a verdict, each prefixed "renamecheck: "."""
    if verdict.refused:
        code, lines = 2, [*verdict.refused, "refused"]
    elif verdict.differ:
        code, lines = 1, list(verdict.differ)
    else:
        counts = f"{verdict.modules} modules, {verdict.statements} statements equal; " + (
            f"{verdict.renamed} objects renamed ({len(verdict.linked)} linked)"
            if verdict.group == "rename"
            else f"{verdict.group}: {verdict.renamed} objects"
        )
        rows = [f"rows {row}" for row in verdict.rows]
        code, lines = 0, [*verdict.linked, *verdict.checked, *rows, *verdict.read, counts]
    return code, [f"renamecheck: {line}" for line in lines]


def main(argv: Sequence[str]) -> int:
    """The command line; run through the package import (gate.bench.renamecheck), never a __main__ copy, so the rule
    modules and this one share one Binding class."""
    signal.signal(signal.SIGCHLD, signal.SIG_DFL)
    term.install()
    try:
        if not 2 <= len(argv) <= 3:
            print(USAGE, file=sys.stderr, flush=True)
            return 2
        after = argv[2] if len(argv) == 3 else ""
        code, lines = verdict_lines(rename_verdict(os.getcwd(), posixpath.normpath(argv[0]), argv[1], after))
    except GitFailure as e:
        print(f"renamecheck: {e}", file=sys.stderr, flush=True)
        return 2
    except BaseException as e:  # every other failure, a stop included, is exit 2 with its reason
        print(f"renamecheck: internal error: {type(e).__name__}: {e}", file=sys.stderr, flush=True)
        raise SystemExit(2) from e
    for line in lines:
        print(line, flush=True)
    return code


if __name__ == "__main__":
    from gate.bench import renamecheck as package_copy

    sys.exit(package_copy.main(sys.argv[1:]))
