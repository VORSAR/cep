"""The Python rename proof's strings (S1.1c-12 design note v4 §2.8, §3.6 "Strings"): the string constants that spell
an old name, the literals entries the token rule (rename_pairing.py) judges, and the kept strings a non-literal lookup
could reach."""

import ast
import dataclasses
import io
import re
import tokenize

from gate.bench import rename_map, rename_pairing, rename_scan, rename_scopes
from gate.bench.rename_lookups import GETTER_FACTORIES, LOOKUP_BUILTINS, argparse_cli_strings

# The tokens that hold string text: a whole string or bytes token, or one constant part of an f-string or t-string.
STRING_PART_TOKENS = frozenset({"STRING", "FSTRING_MIDDLE", "TSTRING_MIDDLE"})
TEMPLATE_STRING_STARTS = frozenset({"FSTRING_START", "TSTRING_START"})
TEMPLATE_STRING_ENDS = frozenset({"FSTRING_END", "TSTRING_END"})
STRING_PREFIX = re.compile(r"^[bBrRuUfFtT]*(?=[\"'])")  # a string token's prefix letters, before its quote
QUOTE_CHARACTERS = "\"'`"
IDENTIFIER_RUN = re.compile(r"[A-Za-z_][A-Za-z0-9_]*")
DEFINITIONS = (ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)
DOCSTRING_OWNERS = (ast.Module, *DEFINITIONS)
KEPT_LOOKUP_REASON = "a kept string there could name the renamed object"
CLI_CHANGE = "a CLI change is not a rename"
EVERY_LINE = (1, 1 << 62)  # a bare scope's line range covering a whole module


# The string scan (design note §3.6 "Strings"), the literals entries (§2.8) and the kept strings (§2.8, NR-3).


@dataclasses.dataclass(frozen=True)
class StringPart:
    """One string token, or one constant part of an f-string or t-string: its source text, its 1-based line, its
    span in the file's text, and whether it is a docstring."""

    text: str
    line: int
    span: rename_pairing.TextSpan
    docstring: bool = False


@dataclasses.dataclass(frozen=True)
class SpellingScope:
    """Where the string scan reports one map entry's old spelling (a py entry's object, a moved module's bare name)
    renamed to a new one: the modules (and the line range in each) whose strings the bare spelling is searched in, and
    the entry's qualified spellings, searched everywhere (an object's, _qualified_pattern; a moved module's dotted
    name, old path and import source text; none for a local)."""

    entry: str
    old: str
    to: str
    bare_lines: dict[str, tuple[int, int]]
    dotted: re.Pattern[str] | None
    moved_from: str = ""  # a moved file's old path: its base name is searched as a path (E-1)


@dataclasses.dataclass(frozen=True)
class _SourceSide:
    """One side of the compare: every module by dotted name, and every file's text by repo-relative path."""

    index: dict[str, rename_scopes.PyModule]
    texts: dict[str, str]


def string_refusals(
    before_index: dict[str, rename_scopes.PyModule],
    after_index: dict[str, rename_scopes.PyModule],
    rmap: rename_map.RenameMap,
    resolved: list[tuple[int, rename_scopes.Binding]],
    before_texts: dict[str, str],
    after_texts: dict[str, str],
) -> list[str]:
    """The string refusals of design note §3.6 and §2.8, in order: each resolved py[] entry's old spelling left in an
    after-side string that is neither kept nor in a checked document, each .py literals entry not located, not inside
    one string token or not a rename under the token rule, each source kept entry not unchanged or in a module that
    performs a lookup its string could feed, and each one whose string spells no old name (scankept.go's
    unmatchedKeptRefusals: a stale entry must not pass silently). A moved file's pattern or fragment left in a string
    is refused after the old spellings, as the leftover scan of non-.py files prints it (_glob_refusals)."""
    before = _SourceSide(before_index, before_texts)
    after = _SourceSide(after_index, after_texts)
    kept_refused, held = _kept_refusals(before, after, rmap)
    kept_parts = {(rmap.kept[i].file, part.span.start, part.span.end) for i, part in held.items()}
    refused = _spelled_refusals(before, after, rmap, resolved, kept_parts)
    refused.extend(_glob_refusals(before, after, rmap, kept_parts))
    refused.extend(_literal_refusals(before, rmap))
    refused.extend(kept_refused)
    refused.extend(_unmatched_kept_refusals(rmap, resolved, held))
    return refused


def string_parts(text: str) -> list[StringPart]:
    """Every string token and f-string or t-string constant part of a module's text, in source order."""
    tokens = list(tokenize.generate_tokens(io.StringIO(text).readline))
    line_starts = _line_starts(text)
    docstrings = _docstring_starts(text)
    parts: list[StringPart] = []
    for k, token in enumerate(tokens):
        if tokenize.tok_name[token.type] not in STRING_PART_TOKENS:
            continue
        start = line_starts[token.start[0] - 1] + token.start[1]
        ends_at = token.end if tokenize.tok_name[token.type] == "STRING" else tokens[k + 1].start
        end = line_starts[ends_at[0] - 1] + ends_at[1]
        key = (token.start[0], len(token.line[: token.start[1]].encode()))
        span = rename_pairing.TextSpan(start, end)
        parts.append(StringPart(text[start:end], token.start[0], span, key in docstrings))
    return parts


def string_tokens(text: str) -> list[StringPart]:
    """Every whole string token of a module's text, in source order, as the Go proof reads one (pystrings.go
    pythonStringTokens): a plain string, or an f-string or t-string from its prefix to its closing quote, fields and
    all its lines included (an f-string nested in a field is part of the outer one); the line is the token's first."""
    line_starts = _line_starts(text)
    tokens: list[StringPart] = []
    depth = 0
    opened = (0, 0)
    for token in tokenize.generate_tokens(io.StringIO(text).readline):
        kind = tokenize.tok_name[token.type]
        if kind in TEMPLATE_STRING_STARTS:
            opened = token.start if depth == 0 else opened
            depth += 1
            continue
        if kind in TEMPLATE_STRING_ENDS:
            depth -= 1
            if depth:
                continue
            first = opened
        elif kind == "STRING" and not depth:
            first = token.start
        else:
            continue
        start = line_starts[first[0] - 1] + first[1]
        end = line_starts[token.end[0] - 1] + token.end[1]
        tokens.append(StringPart(text[start:end], first[0], rename_pairing.TextSpan(start, end)))
    return tokens


def _line_starts(text: str) -> list[int]:
    """Each line's offset, a line ending after "\n" only, as tokenize and the AST count lines (str.splitlines also
    splits on U+2028, a form feed and others)."""
    return [0, *(i + 1 for i, character in enumerate(text) if character == "\n")]


def _docstring_starts(text: str) -> set[tuple[int, int]]:
    """The (line, UTF-8 column) of every module, class and function docstring (docstrings count as comments)."""
    starts: set[tuple[int, int]] = set()
    for node in ast.walk(ast.parse(text)):
        if not (isinstance(node, DOCSTRING_OWNERS) and node.body and isinstance(first := node.body[0], ast.Expr)):
            continue
        if isinstance(first.value, ast.Constant) and isinstance(first.value.value, str):
            starts.add((first.value.lineno, first.value.col_offset))
    return starts


def _inside_kept_token(path: str, part: StringPart, kept_parts: set[tuple[str, int, int]]) -> bool:
    """Whether the string part lies inside a whole string token that a kept entry holds."""
    return any(file == path and start <= part.span.start and part.span.end <= end for file, start, end in kept_parts)


def _identifier_runs(part: StringPart) -> list[tuple[int, str]]:
    """Each identifier run of the part's text after its prefix letters: its offset in the text, and the run."""
    prefix = STRING_PREFIX.match(part.text)
    return [(run.start(), run.group()) for run in IDENTIFIER_RUN.finditer(part.text, prefix.end() if prefix else 0)]


def before_path(rmap: rename_map.RenameMap, path: str) -> str:
    """The before-side path of an after-side file: a files move's from, else the path itself."""
    return next((move.from_ for move in rmap.files if move.to == path), path)


# The scan: every after-side string that spells an old name.


def _spelled_refusals(
    before: _SourceSide,
    after: _SourceSide,
    rmap: rename_map.RenameMap,
    resolved: list[tuple[int, rename_scopes.Binding]],
    kept_parts: set[tuple[str, int, int]],
) -> list[str]:
    parts = {name: string_parts(after.texts[module.path]) for name, module in sorted(after.index.items())}
    scopes = spelling_scopes(before.index, before.texts, after.index, rmap, resolved)
    refused: list[str] = []
    for scope in scopes:
        for name in sorted(after.index):
            path = after.index[name].path
            if path in rmap.checked:
                continue
            for part in parts[name]:
                if _inside_kept_token(path, part, kept_parts) or not spelled_offsets(scope, name, part):
                    continue
                message = (
                    f'{scope.entry}: "{scope.old}" is spelled in a string at {path}:{part.line};'
                    " list it in literals or kept"
                )
                if message not in refused:
                    refused.append(message)
    return refused


def _glob_refusals(
    before: _SourceSide, after: _SourceSide, rmap: rename_map.RenameMap, kept_parts: set[tuple[str, int, int]]
) -> list[str]:
    """Each moved file's pattern or fragment left in an after-side .py string that is neither kept, in a docstring
    nor in a checked document, by module and line (decisions.md, S1.1c-12's PR 1 review, answer 5): `leftover
    <path>:<line>: "<token>" (pattern|fragment)`, as the leftover scan of non-.py files prints it. A pattern token
    written for the new name is no leftover (rename_scan.written_for_new_name, GLOB-GO deviation 1)."""
    needles = _glob_needles(rmap)
    if not needles:
        return []
    refused: list[str] = []
    for _, module in sorted(after.index.items()):
        path = module.path
        if path in rmap.checked:
            continue
        text = after.texts[path]
        before_text = before.texts.get(before_path(rmap, path), "")
        for part in string_parts(text):
            if part.docstring or _inside_kept_token(path, part, kept_parts):
                continue
            for start, token, needle in _glob_tokens(part.text, needles):
                if rename_scan.written_for_new_name(needle, token, before_text):
                    continue
                line = part.line + part.text.count("\n", 0, start)
                message = f'leftover {path}:{line}: "{token}" ({needle.kind})'
                if message not in refused:
                    refused.append(message)
    return refused


def _glob_needles(rmap: rename_map.RenameMap) -> list[rename_scan.Needle]:
    """Each moved file's pattern and fragment needles (rename_scan.base_name_needles), in order."""
    kinds = (rename_scan.PATTERN, rename_scan.FRAGMENT)
    return [needle for needle in rename_scan.base_name_needles(rmap) if needle.kind in kinds]


def _glob_tokens(text: str, needles: list[rename_scan.Needle]) -> list[tuple[int, str, rename_scan.Needle]]:
    """The needles' outermost spans in a string part's text (rename_scan.needle_spans, the spans the leftover scan of
    non-.py files reads), by offset (rename_scan.outermost_spans): each span's offset, its token and its needle."""
    spans = [(start, end, needle) for needle in needles for start, end in rename_scan.needle_spans(text, needle)]
    return [(start, text[start:end], needle) for start, end, needle in rename_scan.outermost_spans(spans)]


def spelling_scopes(
    before_index: dict[str, rename_scopes.PyModule],
    before_texts: dict[str, str],
    side_index: dict[str, rename_scopes.PyModule],
    rmap: rename_map.RenameMap,
    resolved: list[tuple[int, rename_scopes.Binding]],
) -> list[SpellingScope]:
    """Each resolved object's spelling scope, then each moved module's, in order, over the modules of side_index: the
    after side's (the string scan) or before_index itself (the edit scope, rename_editscope.py)."""
    hierarchy = rename_scopes.Hierarchy(before_index)
    references = {
        name: set(rename_scopes.references(before_index, name, hierarchy).values())
        | rename_scan.imported_references(before_index, name)
        for name in sorted(before_index)
    }
    aliases = rename_scan.module_aliases(before_index)
    moves = [move for move in rmap.files if move.from_.endswith(".py") and side_index is not before_index]
    names = {rename_scopes.module_of_path(m.from_): rename_scopes.module_of_path(m.to) for m in moves}
    scopes: list[SpellingScope] = []
    for i, binding in resolved:
        lines = _bare_scope(hierarchy, side_index, references, binding, names)
        # the fixed set's .py drivers (§2.10): a driver naming the module only as a string is searched whole
        drivers = rename_scan.drivers_naming_module(before_index, before_texts, binding.module)
        for name, module in sorted(side_index.items()):
            path = module.path if side_index is before_index else before_path(rmap, module.path)
            if path in drivers:
                lines[name] = EVERY_LINE
        renamed = rmap.py[i]
        entry = f"py[{i}]: {renamed.module}:{renamed.object}"
        qualified = _qualified_pattern(binding, aliases.get(binding.module, set()))
        scopes.append(SpellingScope(entry, binding.name, renamed.to, lines, qualified))
    for i, needle in rename_scan.moved_module_needles(rmap):
        lines = {name: EVERY_LINE for name, module in side_index.items() if module.path in needle.fixed}
        qualified = _moved_module_pattern(rmap.files[i].from_)
        entry = f"files[{i}]: {rmap.files[i].from_}"
        scopes.append(SpellingScope(entry, needle.text, needle.to, lines, qualified, rmap.files[i].from_))
    return scopes


def spelled_offsets(scope: SpellingScope, module: str, part: StringPart) -> list[int]:
    """The file offset of each old spelling the string scan reports in a string of the module: a whole identifier run
    on a line the bare spelling is searched in, then the last name of a whole dotted spelling; none in a docstring.
    The scan (_spelled_refusals) and the edit scope (rename_editscope.py) share this test, so they cannot disagree."""
    if part.docstring or scope.old not in part.text:
        return []
    offsets: list[int] = []
    lines = scope.bare_lines.get(module)
    if lines is not None and lines[0] <= part.line <= lines[1]:
        offsets.extend(at for at, spelling in _identifier_runs(part) if spelling == scope.old)
    if scope.dotted is not None:
        offsets.extend(found.end() - len(scope.old) for found in scope.dotted.finditer(part.text))
    if scope.moved_from:
        offsets.extend(_base_name_offsets(scope.moved_from, part))
    return [part.span.start + at for at in sorted(set(offsets))]


def _base_name_offsets(old_path: str, part: StringPart) -> list[int]:
    """The offset in the part's text of each moved file's old base name (with its extension) as a whole path segment
    (fix round E-1; the Go proof's baseNameOccurrences, byte for byte): no name byte touches either end, and the
    directory spelled before it and the old directory end in the same whole segments; nothing known before it (a whole
    token, a computed part) agrees with every directory."""
    return [found.start() for found in rename_scan.base_name_occurrences(part.text, *_directory_and_base(old_path))]


def _directory_and_base(old_path: str) -> tuple[str, str]:
    directory, _, base = old_path.rpartition("/")
    return directory or ".", base


def _moved_module_pattern(old_path: str) -> re.Pattern[str]:
    """A moved module's qualified spellings (design note §2.10 row 1, §3.7), each ending on its old bare name and
    searched in every module's strings: the dotted module name, the old path (before its .py) and the import source
    text `from <package> import <name>`; never a part of a longer dotted name, path or word."""
    module = rename_scopes.module_of_path(old_path)
    package, _, name = module.rpartition(".")
    forms = [
        rf"(?<![\w./]){re.escape(module)}(?!\w)",
        rf"(?<![\w./]){re.escape(old_path.removesuffix('.py'))}(?=\.py(?!\w))",
    ]
    if package:
        forms.append(rf"(?<![\w.])from\s+{re.escape(package)}\s+import\s+{re.escape(name)}(?!\w)")
    return re.compile("|".join(forms))


def _qualified_pattern(binding: rename_scopes.Binding, aliases: set[str]) -> re.Pattern[str] | None:
    """The object's qualified spellings (design note §2.10 row 1), each ending on its old name and searched in every
    module's strings: <module>.<scope…>.<old> under the dotted module name, its last segment and every name an import
    binds the module to; for a member, <Class>.<old> after any prefix; for a module-level object, the import source text
    `from <module> import <old>`. A local has none."""
    if binding.holder >= 0:
        return None
    path = (*binding.scope, binding.name)
    heads = sorted({binding.module, binding.module.rpartition(".")[2], *aliases})
    forms = [rf"(?<![\w.]){re.escape('.'.join((head, *path)))}(?!\w)" for head in heads]
    if binding.scope:
        forms.append(rf"(?<!\w){re.escape('.'.join(path[-2:]))}(?!\w)")
    else:
        module, name = re.escape(binding.module), re.escape(binding.name)
        forms.append(rf"(?<![\w.])from\s+{module}\s+import\s+(?:\w+\s*,\s*)*{name}(?!\w)")
    return re.compile("|".join(forms))


def _bare_scope(
    hierarchy: rename_scopes.Hierarchy,
    side_index: dict[str, rename_scopes.PyModule],
    references: dict[str, set[rename_scopes.Reference]],
    binding: rename_scopes.Binding,
    moved: dict[str, str],
) -> dict[str, tuple[int, int]]:
    """The modules of side_index, and the line range in each, whose strings the bare old spelling is searched in
    (design note §2.10, widened by the coordinator): a local's function; a module-level object's module and every
    module that refers to that module (an import of it, used or not, or a name or dotted reference into it); a
    member's module and every module that refers to its class or a class of its hierarchy (an import of it, too), or
    has an unresolved attribute access of its old spelling. moved gives a moved module's name on that side."""
    declaring = moved.get(binding.module, binding.module)
    if binding.holder >= 0:
        module = side_index.get(declaring)
        node = module and _function_node(module.tree, binding.scope)
        return {declaring: (node.lineno, node.end_lineno or node.lineno) if node else EVERY_LINE}
    scope = {declaring: EVERY_LINE}
    for name, found in references.items():
        if any(_reaches(hierarchy, binding, value) for value in found):
            scope[moved.get(name, name)] = EVERY_LINE
    return {name: lines for name, lines in scope.items() if name in side_index}


def _reaches(
    hierarchy: rename_scopes.Hierarchy, binding: rename_scopes.Binding, value: rename_scopes.Reference
) -> bool:
    """Whether a reference makes its module refer to the object's module (a module-level object) or to the object's
    class or hierarchy (a member)."""
    if not binding.scope:
        return value == rename_scopes.RepoModule(binding.module) or (
            isinstance(value, rename_scopes.Binding) and value.module == binding.module
        )
    if value == rename_scopes.Unresolved(binding.name, "attribute"):
        return True
    if not isinstance(value, rename_scopes.Binding):
        return False
    owner = rename_scopes.Binding(binding.module, binding.scope[:-1], binding.scope[-1])
    classes = [value]
    if value.scope and value.holder < 0:
        classes.append(rename_scopes.Binding(value.module, value.scope[:-1], value.scope[-1]))
    return any(
        hierarchy.is_class(cls) and (owner in hierarchy.mro(cls) or cls in hierarchy.mro(owner)) for cls in classes
    )


def _function_node(tree: ast.Module, path: tuple[str, ...]) -> ast.AST | None:
    node: ast.AST = tree
    for name in path:
        found = [child for child in getattr(node, "body", []) if isinstance(child, DEFINITIONS) and child.name == name]
        if not found:
            return None
        node = found[0]
    return node


# literals entries in .py files.


def _literal_refusals(before: _SourceSide, rmap: rename_map.RenameMap) -> list[str]:
    pairs = rename_pairing.rename_pairs(rmap)
    refused: list[str] = []
    for i, literal in enumerate(rmap.literals):
        if not literal.file.endswith(".py"):
            continue
        text = before.texts.get(before_path(rmap, literal.file), "")
        start, message = locate_literal(i, literal, text)
        if not message:
            message = _outside_string_refusal(i, literal, text, start)
        if not message:
            reason, ok = rename_pairing.token_rule(between_quotes(literal.from_), between_quotes(literal.to), pairs)
            if not ok:
                message = f'literals[{i}]: "{literal.from_}" → "{literal.to}" is not a rename under this map ({reason})'
        if not message and _is_cli_string(text, start):
            at = f"{literal.file}:{text.count(chr(10), 0, start) + 1}"
            message = f'literals[{i}]: "{literal.from_}" at {at} is an argparse flag, dest or choice; {CLI_CHANGE}'
        if message:
            refused.append(message)
    return refused


def _is_cli_string(text: str, start: int) -> bool:
    """Whether the before text's offset lies in a flag, dest or choices string of an add_argument (§3.6 argparse)."""
    try:
        tree = ast.parse(text)
    except SyntaxError:
        return False
    line = text.count("\n", 0, start) + 1
    column = len(text[text.rfind("\n", 0, start) + 1 : start].encode())
    return any(
        node.lineno == line == node.end_lineno and node.col_offset <= column < (node.end_col_offset or 0)
        for node in argparse_cli_strings(tree)
    )


def locate_literal(i: int, literal: rename_map.LiteralEdit, text: str) -> tuple[int, str]:
    """The literal's start offset in the before text: the one occurrence starting on its line, or the file's only
    occurrence when the line is absent (the Go reference's locateLiteral, message for message). An occurrence inside
    a longer word is none."""
    starts: list[int] = []
    inside_words = False
    offset = text.find(literal.from_)
    while offset >= 0:
        if literal.line == 0 or text.count("\n", 0, offset) + 1 == literal.line:
            if _is_inside_longer_word(text, offset, offset + len(literal.from_)):
                inside_words = True
            else:
                starts.append(offset)
        offset = text.find(literal.from_, offset + 1)
    at = f"{literal.file}:{literal.line}" if literal.line > 0 else literal.file
    if len(starts) == 1:
        return starts[0], ""
    if not starts and inside_words:
        return 0, f'literals[{i}]: "{literal.from_}" at {at} is part of a longer word'
    if not starts:
        return 0, f'literals[{i}]: "{literal.from_}" not found in {at}'
    if literal.line > 0:
        return 0, f'literals[{i}]: "{literal.from_}" occurs {len(starts)} times at {at}'
    return 0, f'literals[{i}]: "{literal.from_}" occurs {len(starts)} times in {at}; give its line'


def _is_inside_longer_word(text: str, start: int, end: int) -> bool:
    """Whether an identifier character (an ASCII letter or digit, "_", or any non-ASCII character) touches text's
    span at an end that is itself one."""
    return (start > 0 and _continues_identifier(text[start - 1]) and _continues_identifier(text[start])) or (
        end < len(text) and _continues_identifier(text[end - 1]) and _continues_identifier(text[end])
    )


def _continues_identifier(character: str) -> bool:
    return character == "_" or not character.isascii() or character.isalnum()


def _outside_string_refusal(i: int, literal: rename_map.LiteralEdit, text: str, start: int) -> str:
    end = start + len(literal.from_)
    if any(p.span.start <= start and end <= p.span.end for p in string_parts(text)):
        return ""
    line = text.count("\n", 0, start) + 1
    return f'literals[{i}]: "{literal.from_}" at {literal.file}:{line} is not inside one string literal'


def between_quotes(s: str) -> str:
    """The text between a whole quoted token's outer quotes; other text as is (the Go reference's betweenQuotes)."""
    if len(s) >= 2 and s[0] in QUOTE_CHARACTERS and s[-1] == s[0]:
        return s[1:-1]
    return s


# kept entries in source files.


def _kept_refusals(
    before: _SourceSide, after: _SourceSide, rmap: rename_map.RenameMap
) -> tuple[list[str], dict[int, StringPart]]:
    """The kept refusals, and the after-side string part each .py kept entry holds, by the entry's index."""
    modules = {module.path: module for module in after.index.values()}
    refused: list[str] = []
    held: dict[int, StringPart] = {}
    for i, kept in enumerate(rmap.kept):
        if kept.file == rename_map.NETS_FILE or not kept.file.endswith(".py"):
            continue
        before_text = before.texts.get(before_path(rmap, kept.file), "")
        after_text = after.texts.get(kept.file, "")
        after_line = rename_pairing.kept_line_map(before_text, after_text).get(kept.line)
        if after_line is None:
            # a line of a changed block whose line counts differ: the entry names nothing (scankept.go)
            refused.append(f"kept[{i}]: matches no occurrence of an old spelling at {kept.file}:{kept.line}")
            continue
        before_same = [p for p in string_tokens(before_text) if p.line == kept.line and p.text == kept.text]
        if len(before_same) <= kept.index:
            refused.append(f'kept[{i}]: "{kept.text}" names no string token at {kept.file}:{kept.line}')
            continue
        after_same = [p for p in string_tokens(after_text) if p.line == after_line and p.text == kept.text]
        if len(after_same) <= kept.index:
            refused.append(f'kept[{i}]: "{kept.text}" is not unchanged at {kept.file}:{after_line}')
            continue
        part = after_same[kept.index]
        held[i] = part
        module = modules.get(kept.file)
        if module is None:
            continue
        computed, literal_names = _lookups(module.tree)
        if computed:
            at = f"{kept.file}:{min(computed)}"
            refused.append(f"kept[{i}]: {kept.file} performs a non-literal lookup at {at}; {KEPT_LOOKUP_REASON}")
        elif (part.line, _utf8_column(after_text, part)) in literal_names:
            at = f"{kept.file}:{part.line}"
            refused.append(f'kept[{i}]: "{kept.text}" names the attribute of a lookup at {at}; {KEPT_LOOKUP_REASON}')
    return refused, held


def _unmatched_kept_refusals(
    rmap: rename_map.RenameMap, resolved: list[tuple[int, rename_scopes.Binding]], held: dict[int, StringPart]
) -> list[str]:
    """Each held .py kept entry whose string holds no old spelling as a whole word: no renamed object's old name
    (its dotted spelling included) and no moved file's old path, module or bare module name; nor a moved file's
    pattern or fragment (a held string is unchanged, so the before side holds its pattern token too)."""
    spellings = {binding.name for _, binding in resolved}
    spellings |= {needle.text for _, needle in rename_scan.moved_module_needles(rmap)}
    moved = [move.from_ for move in rmap.files]
    moved += [rename_scopes.module_of_path(path) for path in moved if path.endswith(".py")]
    glob_needles = _glob_needles(rmap)
    refused: list[str] = []
    for i, part in sorted(held.items()):
        if (
            spellings & {run for _, run in _identifier_runs(part)}
            or any(_whole_word(part.text, path) for path in moved)
            or _glob_tokens(part.text, glob_needles)
        ):
            continue
        kept = rmap.kept[i]
        refused.append(f"kept[{i}]: matches no occurrence of an old spelling at {kept.file}:{kept.line}")
    return refused


def _whole_word(text: str, needle: str) -> bool:
    return re.search(rf"(?<![A-Za-z0-9_]){re.escape(needle)}(?![A-Za-z0-9_])", text) is not None


def _utf8_column(text: str, part: StringPart) -> int:
    line_start = text.rfind("\n", 0, part.span.start) + 1
    return len(text[line_start : part.span.start].encode())


def _is_patch(expr: ast.expr) -> bool:
    return (isinstance(expr, ast.Name) and expr.id == "patch") or (
        isinstance(expr, ast.Attribute) and expr.attr == "patch"
    )


def _is_literal_name(expr: ast.expr) -> bool:
    return isinstance(expr, ast.Constant) and isinstance(expr.value, str)


def _lookup_names(call: ast.Call) -> tuple[list[ast.expr], bool]:
    """The name arguments of an attribute lookup call, and whether it looks up every name (patch.multiple with **)."""
    func, args = call.func, call.args
    if isinstance(func, ast.Name) and func.id in LOOKUP_BUILTINS:
        return args[1:2], False
    if isinstance(func, ast.Attribute) and _is_patch(func.value) and func.attr == "object":
        return [*args[1:2], *(k.value for k in call.keywords if k.arg == "attribute")], False
    if isinstance(func, ast.Attribute) and _is_patch(func.value) and func.attr == "multiple":
        return [], any(k.arg is None for k in call.keywords)
    factory = func.attr if isinstance(func, ast.Attribute) else func.id if isinstance(func, ast.Name) else ""
    if factory in GETTER_FACTORIES:
        return list(args[:1] if factory == "methodcaller" else args), False
    return [], False


def _lookups(tree: ast.Module) -> tuple[list[int], set[tuple[int, int]]]:
    """The lines of every non-literal attribute lookup (NR-3), and the (line, column) of every literal name a lookup
    call is given."""
    computed: list[int] = []
    literal_names: set[tuple[int, int]] = set()
    for node in ast.walk(tree):
        if not isinstance(node, ast.Call):
            continue
        names, every_name = _lookup_names(node)
        if every_name or any(not _is_literal_name(name) for name in names):
            computed.append(node.lineno)
        literal_names.update((n.lineno, n.col_offset) for n in names if _is_literal_name(n))
    return computed, literal_names
