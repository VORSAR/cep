"""The Python rename proof's strings: the string constants that spell an old name, the literals entries the token rule
(rename_pairing.py) judges or, in a map that holds nothing else, the labels they edit, and the kept strings a
non-literal lookup could reach.

A map of literals alone is refused wherever the proof cannot tell that a string is only shown to a reader. Two readers
it does not see, so each edit is printed for the reviewers: a script that finds the module by a pattern of its own (a
gate row's is read from gate/registry.json) and looks for the text it prints, and another file that counts, measures or
digests the module's text, which an edited comment changes too. An entry in a file that is no Python is rule T's
(rename_others.py), which takes renames only."""

import ast
import dataclasses
import functools
import io
import json
import re
import tokenize
import unittest
import warnings

from gate.bench import rename_map, rename_pairing, rename_repo, rename_rows, rename_scan, rename_scopes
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


# The string scan, the literals entries and the kept strings.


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
    moved_from: str = ""  # a moved file's old path: its base name is searched as a path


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
    """The string refusals, in order: each resolved py[] entry's old spelling left in an
    after-side string that is neither kept nor in a checked document, each .py literals entry not located, not inside
    one string token or not a rename under the token rule (in a literals-only map, not the edit of a label:
    _label_refusals), each source kept entry not unchanged or in a module that
    performs a lookup its string could feed, and each one whose string spells no old name (scankept.go's
    unmatchedKeptRefusals: a stale entry must not pass silently). A moved file's pattern or fragment left in a string
    is refused after the old spellings, as the leftover scan of non-.py files prints it (_glob_refusals)."""
    before = _SourceSide(before_index, before_texts)
    after = _SourceSide(after_index, after_texts)
    kept_refused, held = _kept_refusals(before, after, rmap)
    kept_parts = {(rmap.kept[i].file, part.span.start, part.span.end) for i, part in held.items()}
    refused = _spelled_refusals(before, after, rmap, resolved, kept_parts)
    refused.extend(_glob_refusals(before, after, rmap, kept_parts))
    refused.extend(_label_refusals(before, after, rmap) if is_literals_only(rmap) else _literal_refusals(before, rmap))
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
    nor in a checked document, by module and line: `leftover <path>:<line>: "<token>" (pattern|fragment)`, as the
    leftover scan of non-.py files prints it. A pattern token written for the new name is no leftover
    (rename_scan.written_for_new_name)."""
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
        # the fixed set's .py drivers: a driver naming the module only as a string is searched whole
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
    (the Go proof's baseNameOccurrences, byte for byte): no name byte touches either end, and the
    directory spelled before it and the old directory end in the same whole segments; nothing known before it (a whole
    token, a computed part) agrees with every directory."""
    return [found.start() for found in rename_scan.base_name_occurrences(part.text, *_directory_and_base(old_path))]


def _directory_and_base(old_path: str) -> tuple[str, str]:
    directory, _, base = old_path.rpartition("/")
    return directory or ".", base


def _moved_module_pattern(old_path: str) -> re.Pattern[str]:
    """A moved module's qualified spellings, each ending on its old bare name and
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
    """The object's qualified spellings, each ending on its old name and searched in every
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
    """The modules of side_index, and the line range in each, whose strings the bare old spelling is searched in: a
    local's function; a module-level object's module and every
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
    """Whether the before text's offset lies in a flag, dest or choices string of an add_argument."""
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


# A literals-only map (a string-only commit): each listed edit is the whole change. The text is free, so what keeps the
# tests as they were is that no code reads it: the string may only be shown to a reader. A string joined from several
# tokens is one constant: its entry's from is the source text from the first token's opening quote to the last one's
# closing quote, line breaks and indentation included, its line the first token's, and its to the same for the new
# text; an edit inside one token may list that part alone.

NOT_ONE_STRING = "is not an edit inside one string constant"
MORE_THAN_A_LABEL = "may be more than a label"
# The names through which code reads or writes a namespace as data, where a name's readers do not show.
NAMESPACE_READS = frozenset({"locals", "globals", "vars", "eval", "exec", "dir", "setattr", "modules", "attrgetter"})
NAMESPACE_READS |= frozenset({"__dict__", "__globals__", "__builtins__", "f_locals", "f_globals", "_getframe"})
# The names that load a module from its path or its name held in a string.
MODULE_LOADERS = frozenset({"spec_from_file_location", "SourceFileLoader", "run_path", "run_module", "import_module"})
MODULE_LOADERS |= frozenset({"resolve_name", "loadTestsFromName", "loadTestsFromNames", "__import__", "exec"})
# The names through which a module may read what it, or a script it runs, prints.
OUTPUT_CAPTURES = frozenset({"redirect_stdout", "redirect_stderr", "StringIO", "dup2", "subprocess", "popen", "patch"})
OUTPUT_CAPTURES |= frozenset({"setattr", "pty", "create_subprocess_exec", "create_subprocess_shell"})
# The modules that read a module's own text.
SOURCE_READERS = frozenset({"inspect", "linecache"})
# The calls between __file__ and the directory a module may find by it.
PATH_FORMS = frozenset({"abspath", "realpath", "normpath", "fspath", "str", "Path", "resolve", "absolute"})
# The names through which Python code starts a process.
PROCESS_STARTERS = frozenset({"subprocess", "popen", "system", "posix_spawn", "posix_spawnp", "execv", "execvp"})
STANDARD_STREAMS = frozenset({"sys.stdout", "sys.stderr"})
TEST_CASES = frozenset({"unittest.TestCase", "unittest.IsolatedAsyncioTestCase"})
# What a test class may define to read or drop the message of its assertions, beside the assertion itself.
FAILURE_HOOKS = ("failureException", "longMessage", "_formatMessage", "run", "__call__", "debug", "defaultTestResult")
# The names by which a module may read a failure once unittest has it, or choose what does.
FAILURE_READERS = frozenset({"_outcome", "TestResult", "TextTestResult", "TextTestRunner", "testRunner", "load_tests"})
FAILURE_READERS |= frozenset({"addFailure", "addSubTest", "exc_info", "last_exc", "last_value", "format_exc"})
FAILURE_READERS |= frozenset({"print_exc", "excepthook", "__getattribute__", "addTypeEqualityFunc"})
# Files that describe the code and are read by people only.
PROSE = re.compile(r"\.md\Z|\Adocs/sprints/")

# Where a value holds the string: () the value is the string itself, else the steps into it, a tuple's position or
# EACH for any element of a list.
type Place = tuple[int | str, ...]
EACH = "each"
DEEPEST = 8  # the longest Place followed: a name bound to a list of itself would have no longest


def is_literals_only(rmap: rename_map.RenameMap) -> bool:
    """Whether the map is a string-only commit's: literals entries, and no entry that renames, moves, merges, removes
    or changes an object."""
    objects = (rmap.go, rmap.py, rmap.files, rmap.packages, rmap.reshapes)
    tests = (rmap.moves, rmap.merges, rmap.removed, rmap.changed)
    return bool(rmap.literals) and not any(objects) and not any(tests)


def _label_refusals(before: _SourceSide, after: _SourceSide, rmap: rename_map.RenameMap) -> list[str]:
    """Each .py entry of a literals-only map that is not located, that overlaps another, or that is not the edit of one
    label (_label_refusal), in map order, then each file whose edits are labels' one by one but not together: of two
    joined strings, either may become a blank and leave a string, both leave none."""
    refused: list[str] = []
    taken: dict[str, list[tuple[int, int, int]]] = {}
    modules = {module.path: module for module in before.index.values()}
    reads: dict[str, _LabelReads] = {}
    for i, literal in enumerate(rmap.literals):
        if not literal.file.endswith(".py"):
            continue
        if literal.file in modules and literal.file not in reads:
            reads[literal.file] = _LabelReads(before, after, modules[literal.file])
        text = before.texts.get(literal.file, "")
        start, message = locate_literal(i, literal, text)
        if not message:
            end = start + len(literal.from_)
            other = next((k for first, last, k in taken.get(literal.file, []) if start < last and first < end), None)
            taken.setdefault(literal.file, []).append((start, end, i))
            if other is not None:
                message = f'literals[{i}]: "{literal.from_}" overlaps literals[{other}]'
            elif reason := _label_refusal(literal, start, reads[literal.file]):
                message = f"literals[{i}]: {reason}"
        if message:
            refused.append(message)
    if not refused:
        for path, spans in sorted(taken.items()):
            edited = before.texts[path]
            for start, end, i in sorted(spans, reverse=True):
                edited = edited[:start] + rmap.literals[i].to + edited[end:]
            if _edited_strings(before.texts[path], edited) is None:
                refused.append(f"literals: {path}: its edits together change more than the text of its strings")
    return refused


def _label_refusal(literal: rename_map.LiteralEdit, start: int, reads: _LabelReads) -> str:
    """Why the entry, located at start, is not the edit of one label: "" when the commit makes it, it changes the text
    of one string constant and nothing else of the module, and that string is only shown to a reader."""
    text = reads.before
    if not rename_map.is_test_module(reads.module.module):
        return f"{literal.file} is no test module"
    if reads.after == text:
        return f"{literal.file} is unchanged; the listed edit was not made"
    edited = text[:start] + literal.to + text[start + len(literal.from_) :]
    at = f"{literal.file}:{text.count(chr(10), 0, start) + 1}"
    shown = f'"{literal.from_}" at {at}'
    edits = _edited_strings(text, edited)
    if edits is None or len(edits) != 1:
        return f'{shown} → "{literal.to}" {NOT_ONE_STRING}'
    if _comments(text) != _comments(edited):
        return f'{shown} → "{literal.to}" changes a comment'
    ((node, new),) = edits
    if (node.lineno, node.col_offset) in _docstring_starts(text):
        return f"{shown} is a docstring; it needs no entry"
    assert isinstance(node.value, str)
    if any(not c.isprintable() and c not in node.value for c in new):
        return f'{shown} → "{literal.to}" adds a character that is not printed'
    if literal.test:
        return f"{shown} has a test key, which names the tests of a subtest; a subtest's name is no label"
    reason = reads.reason(node) or reads.searcher(node.value, new)
    return f"{shown} {MORE_THAN_A_LABEL}: {reason}" if reason else ""


def label_lines(before: dict[str, str], rmap: rename_map.RenameMap) -> list[str]:
    """Each entry of a literals-only map for the reviewers, who alone judge its text: `label <file>:<line>: "<old>" →
    "<new>"`, the two whole values of a Python string, the two spellings in any other file."""
    lines: list[str] = []
    for i, literal in enumerate(rmap.literals):
        text = before.get(literal.file, "")
        start, _ = locate_literal(i, literal, text)
        old, new = literal.from_, literal.to
        edited = text[:start] + new + text[start + len(old) :]
        if literal.file.endswith(".py") and (edits := _edited_strings(text, edited)):
            old, new = str(edits[0][0].value), edits[0][1]
        lines.append(f'label {literal.file}:{text.count(chr(10), 0, start) + 1}: "{old}" → "{new}"')
    return lines


def _edited_strings(before: str, after: str) -> list[tuple[ast.Constant, str]] | None:
    """Each string constant that two texts of a module differ in, as the first one's tree holds it, with its new value;
    None when they differ in anything else, or either is no Python. Docstrings count: they are strings of the trees."""
    try:
        pending: list[tuple[object, object]] = [(ast.parse(before), ast.parse(after))]
    except SyntaxError, ValueError:
        return None
    edits: list[tuple[ast.Constant, str]] = []
    while pending:
        old, new = pending.pop()
        if isinstance(old, list) and isinstance(new, list) and len(old) == len(new):
            pending.extend(zip(old, new, strict=True))
        elif isinstance(old, ast.Constant) and isinstance(new, ast.Constant) and old.kind == new.kind:
            if isinstance(old.value, str) and isinstance(new.value, str):
                edits += [(old, new.value)] if old.value != new.value else []
            elif type(old.value) is not type(new.value) or old.value != new.value:
                return None
        elif isinstance(old, ast.AST) and type(old) is type(new):
            pending.extend((getattr(old, field, None), getattr(new, field, None)) for field in old._fields)
        elif type(old) is not type(new) or old != new:
            return None
    return edits


def _comments(text: str) -> list[str]:
    tokens = tokenize.generate_tokens(io.StringIO(text).readline)
    return [token.string for token in tokens if token.type == tokenize.COMMENT]


class _LabelReads:
    """What a module's code does with one of its strings, followed from the constant through the tuples, lists, names
    and parameters that hold it to each place that reads it. A read the proof knows to show the text only ends the
    walk: an argument of print to a standard stream, or the message of a test's own assertion. Any other is a reason,
    and so is a string of another file that may look for the text in what is printed."""

    def __init__(self, before: _SourceSide, after: _SourceSide, module: rename_scopes.PyModule) -> None:
        index = before.index
        self.index = index
        self.module = module
        self.before, self.after = before.texts[module.path], after.texts.get(module.path)
        self.runners = _runners(module, after)
        self.hierarchy = rename_scopes.Hierarchy(index)
        self.references = rename_scopes.references(index, module.module, self.hierarchy)
        self.imports = rename_repo.external_imports(index, module.tree)
        self.parents = {child: node for node in ast.walk(module.tree) for child in ast.iter_child_nodes(node)}
        self.functions: dict[rename_scopes.Binding, list[ast.AST]] = {}
        for node, scope in rename_repo.walk_scoped(module.tree):
            if isinstance(node, DEFINITIONS):
                own = rename_scopes.Binding(module.module, scope, node.name)
                self.functions.setdefault(own, []).append(node)

    def reason(self, edited: ast.Constant) -> str:
        """Where the code reads the string at edited's place (of another tree of the module) in a way that may depend
        on its text; "" when nothing does."""
        place = (edited.lineno, edited.col_offset, edited.end_lineno, edited.end_col_offset)
        node = next(
            n
            for n in ast.walk(self.module.tree)
            if isinstance(n, ast.Constant) and (n.lineno, n.col_offset, n.end_lineno, n.end_col_offset) == place
        )
        if self.module_reads:
            return self.module_reads
        pending: list[tuple[ast.expr, Place]] = [(node, ())]
        seen: set[tuple[ast.expr, Place]] = set()
        while pending:
            held = pending.pop()
            if held in seen:
                continue
            seen.add(held)
            if len(held[1]) > DEEPEST:
                return self.at(held[0], f"holds it more than {DEEPEST} deep")
            found = self.holders(*held)
            if isinstance(found, str):
                return found
            pending += found
        return ""

    def at(self, node: ast.AST, what: str) -> str:
        return f"{self.module.path}:{getattr(node, 'lineno', 0)} {what}"

    def holders(self, node: ast.expr, place: Place) -> list[tuple[ast.expr, Place]] | str:
        """Each expression the string reaches from node, which holds it at place, by what node stands in: none where
        it is shown or dropped, else where, the reason."""
        parent = self.parents[node]
        match parent:
            case ast.Expr():
                return []
            case ast.FormattedValue(value=value) if value is node:
                return self.holders_of_text(self.parents[parent], place)
            case ast.JoinedStr():
                return self.holders_of_text(parent, place)
            case ast.BinOp(op=ast.Add(), left=left, right=right) if _is_text(left if right is node else right):
                return self.holders_of_text(parent, place)
            case ast.BinOp(op=ast.Mod(), left=ast.Constant(value=str()), right=right) if right is node:
                return [(parent, ())]  # an argument of a % format, shown in the text it makes
            case ast.Tuple(elts=elts) | ast.List(elts=elts) if not any(isinstance(e, ast.Starred) for e in elts):
                step = EACH if isinstance(parent, ast.List) else elts.index(node)
                return [(parent, (step, *place))]
            case ast.Assign(targets=targets):
                return self.bound_to(targets, place)
            case ast.AnnAssign(target=target, value=value) if value is node:
                return self.bound_to([target], place)
            case ast.For(iter=iterable, target=target) | ast.comprehension(iter=iterable, target=target) if (
                iterable is node and place
            ):
                return self.bound_to([target], place[1:])
            case ast.Attribute(attr="append") if place[:1] == (EACH,) and self.appends_to(parent) is not None:
                return []  # the list the string is in gains another element
            case ast.Call():
                return self.argument(parent, node, place)
            case ast.keyword():
                call = self.parents[parent]
                return self.argument(call, node, place) if isinstance(call, ast.Call) else self.at(node, "passes it on")
        return self.at(node, f"reads it in `{_first_line(parent)}`")

    def holders_of_text(self, text: ast.AST, place: Place) -> list[tuple[ast.expr, Place]] | str:
        """The text an f-string or a + makes of the string."""
        if place or not isinstance(text, (ast.JoinedStr, ast.BinOp)):
            return self.at(text, f"reads what holds it in `{_first_line(text)}`")
        return [(text, ())]

    def bound_to(self, targets: list[ast.expr], place: Place) -> list[tuple[ast.expr, Place]] | str:
        """Each read of the names the targets bind to the string, or to what holds it."""
        found: list[tuple[ast.expr, Place]] = []
        for target in targets:
            if isinstance(target, (ast.Tuple, ast.List)) and place:
                if any(isinstance(e, ast.Starred) for e in target.elts):
                    return self.at(target, "unpacks it with a starred name")
                elements = target.elts if place[0] == EACH else target.elts[int(place[0]) :][:1]
                reads = self.bound_to(elements, place[1:])
            else:
                reads = self.reads(self.references.get(target), target, place)
            if isinstance(reads, str):
                return reads
            found += reads
        return found

    def reads(
        self, name: rename_scopes.Reference | None, at: ast.AST, place: Place
    ) -> list[tuple[ast.expr, Place]] | str:
        """Each read of a module-level name, a local or a parameter bound at at; a name of a class, an attribute or an
        item has readers the proof does not see."""
        if not isinstance(name, rename_scopes.Binding) or (name.scope and name.holder < 0):
            return self.at(at, "binds it to what is no plain name")
        if name.name.startswith("__") and name.name.endswith("__"):
            return self.at(at, f"binds it to {name.name}, which Python or a tool reads")
        return [
            (node, place)
            for node, found in self.references.items()
            if found == name and isinstance(node, ast.Name) and isinstance(node.ctx, ast.Load)
        ]

    @functools.cached_property
    def module_reads(self) -> str:
        """Why any string of the module may be read unseen: it imports every name of a module, which may then bind any
        name the string goes to, it reads its names or its own text as data, or another module may read it; "" for a
        module that does none of these."""
        named = _naming(self.module)
        for node in ast.walk(self.module.tree):
            if isinstance(node, ast.alias) and node.name == "*":
                return self.at(node, "imports every name of a module")
            if reads := _spelled(node) & NAMESPACE_READS:
                return self.at(node, f"reads names as data ({min(reads)})")
            names_itself = (
                isinstance(node, ast.Constant) and isinstance(node.value, str) and named.fullmatch(node.value)
            )
            own_file = isinstance(node, ast.Name) and node.id == "__file__" and not self.finds_directory(node)
            if names_itself or own_file or _spelled(node) & SOURCE_READERS:
                return self.at(node, f"may read the module's own text (`{_first_line(node)}`)")
        return self.importer

    def finds_directory(self, node: ast.expr) -> bool:
        """Whether the module's path in node goes only to the directory it names: dirname of it, or .parent."""
        parent = self.parents[node]
        while isinstance(parent, (ast.Call, ast.Attribute)) and _last_name(parent) in PATH_FORMS:
            parent = self.parents[parent]
        return _last_name(parent) in ("dirname", "parent", "parents")

    @functools.cached_property
    def capture(self) -> str:
        """The first place in the module, or in one it imports through any number of modules, that may read what is
        printed; "" when there is none."""
        pending, seen = [self.module], {self.module.module}
        while pending:
            module = pending.pop(0)
            for node in ast.walk(module.tree):
                if reads := _output_captures(node):
                    return f"{module.path}:{getattr(node, 'lineno', 0)} may read what is printed ({min(reads)})"
            for name in sorted(_imported_names(module) & self.index.keys() - seen):
                seen.add(name)
                pending.append(self.index[name])
        return ""

    @functools.cached_property
    def importer(self) -> str:
        """The first module that imports this one, under any package (a script's directory may be on sys.path), or that
        names it and loads modules from strings: it may read the module's names, as the module itself may that way."""
        own = self.module.module.rpartition(".")[2]
        spelled = re.compile(rf"(?<!\w){re.escape(own)}(?!\w)")
        for _, other in sorted(self.index.items()):
            nodes = list(ast.walk(other.tree))
            if any(own in name.split(".") for name in _imported_names(other)):
                return f"{other.path} imports the module"
            strings = [n.value for n in nodes if isinstance(n, ast.Constant) and isinstance(n.value, str)]
            if any(map(spelled.search, strings)) and any(_spelled(node) & MODULE_LOADERS for node in nodes):
                return f"{other.path} names the module and loads modules from strings"
        return ""

    def argument(self, call: ast.Call, node: ast.expr, place: Place) -> list[tuple[ast.expr, Place]] | str:
        """What the function called does with its argument node: shows it, or binds a parameter whose reads follow."""
        function = self.references.get(call.func)
        keyword = next((k.arg for k in call.keywords if k.value is node), "")
        match call.func:
            case ast.Name(id="print") if function == rename_scopes.Unresolved("print", "builtin") and not keyword:
                streams = [rename_repo.qualified_name(k.value, self.imports) for k in call.keywords if k.arg == "file"]
                if all(stream in STANDARD_STREAMS for stream in streams):
                    return self.capture or []
            case ast.Name(id="len") if function == rename_scopes.Unresolved("len", "builtin") and place[:1] == (EACH,):
                return []  # how many elements the list has, not what they are
            case ast.Attribute(attr="append") if (held := self.appends_to(call.func)) is not None:
                return self.reads(held, node, (EACH, *place))
            case ast.Attribute() if self.is_message(call, node, keyword):
                return []
        if isinstance(function, rename_scopes.Binding) and (name := self.parameter(function, call, node, keyword)):
            return self.reads(name, node, place)
        return self.at(node, f"passes it to {_first_line(call.func)}, which the proof does not follow")

    def appends_to(self, function: ast.expr) -> rename_scopes.Binding | None:
        """The name whose append function is, when every binding of the name is a list display; None otherwise."""
        if not isinstance(function, ast.Attribute) or not isinstance(self.parents[function], ast.Call):
            return None
        name = self.references.get(function.value)
        if not isinstance(name, rename_scopes.Binding) or not isinstance(function.value, ast.Name):
            return None
        stores = [n for n, r in self.references.items() if r == name and isinstance(n.ctx, (ast.Store, ast.Del))]
        values = [getattr(self.parents[n], "value", None) for n in stores]
        lists = all(
            isinstance(self.parents[n], (ast.Assign, ast.AnnAssign)) and isinstance(value, ast.List)
            for n, value in zip(stores, values, strict=True)
        )
        return name if stores and lists and name not in self.functions else None

    def parameter(
        self, function: rename_scopes.Binding, call: ast.Call, node: ast.expr, keyword: str | None
    ) -> rename_scopes.Binding | None:
        """The parameter of one of the module's own plain functions that the argument binds; None for a function bound
        twice, decorated, a method or another module's, and for an argument its position or keyword does not place."""
        defined = self.functions.get(function, [])
        rebound = any(r == function and not isinstance(n.ctx, ast.Load) for n, r in self.references.items())
        if len(defined) != 1 or rebound or function.scope or not isinstance(defined[0], ast.FunctionDef):
            return None
        arguments = defined[0].args
        positional = [*arguments.posonlyargs, *arguments.args]
        named = {a.arg for a in (*arguments.args, *arguments.kwonlyargs)}
        if defined[0].decorator_list or defined[0].type_params:
            return None
        if keyword:
            name = keyword if keyword in named else ""
        else:
            before = call.args[: call.args.index(node)] if node in call.args else [ast.Starred(node)]
            placed = not any(isinstance(a, ast.Starred) for a in before) and len(before) < len(positional)
            name = positional[len(before)].arg if placed else ""
        return rename_scopes.Binding(function.module, (function.name,), name, 0) if name else None

    def is_message(self, call: ast.Call, node: ast.expr, keyword: str | None) -> bool:
        """Whether node is the message of a unittest assertion a test makes on itself, outside every with and try: one
        raised there, or in a helper, may be caught and read. A subtest's name is none: it is part of a test's id."""
        assert isinstance(call.func, ast.Attribute)
        around: list[ast.AST] = [call]
        while not isinstance(around[-1], (*DEFINITIONS, ast.Lambda, ast.Module)):
            around.append(self.parents[around[-1]])
        method, name = around[-1], call.func.attr
        owner = self.parents.get(method)
        self_name = self.references.get(call.func.value)
        receiver = self.hierarchy.receiver_class(self_name)
        if (
            any(isinstance(n, (ast.With, ast.AsyncWith, ast.Try, ast.TryStar, ast.GeneratorExp)) for n in around)
            or not (isinstance(method, (ast.FunctionDef, ast.AsyncFunctionDef)) and method.name.startswith("test"))
            or method.decorator_list
            or not (isinstance(owner, ast.ClassDef) and self.parents[owner] is self.module.tree)
            or receiver is None
            or not (name == "fail" or name.startswith("assert"))
            or not hasattr(unittest.TestCase, name)
            or not all(self.is_test_case(cls) and self.keeps(cls, name) for cls in self.family(receiver))
            or any(r == self_name and isinstance(n.ctx, (ast.Store, ast.Del)) for n, r in self.references.items())
            or any(method.name in _spelled(n) for n in self.parents)
            or any(_last_name(n) in (name, *FAILURE_HOOKS) and _is_stored(n) for n in self.parents)
            or self.runs_itself(receiver)
        ):
            return False
        code = getattr(unittest.TestCase, name).__code__
        parameters = code.co_varnames[1 : code.co_argcount]  # what a call may give by place, after self
        if "msg" not in parameters or any(isinstance(a, ast.Starred) for a in call.args):
            return False  # assertRaises hands every other argument to the function it calls, one named msg too
        return keyword == "msg" if keyword else call.args.index(node) == parameters.index("msg")

    def family(self, cls: rename_scopes.Binding) -> list[rename_scopes.Binding]:
        """The test class and the module's classes that derive from it, which run its tests too."""
        derived = [own for own in self.functions if self.hierarchy.is_class(own) and cls in self.hierarchy.mro(own)]
        return [cls, *derived]

    def keeps(self, cls: rename_scopes.Binding, assertion: str) -> bool:
        """Whether the class leaves the assertion, and what unittest does with its failure, as unittest defines it."""
        return not any(self.hierarchy.lookup(cls, hook) for hook in (assertion, *FAILURE_HOOKS))

    def runs_itself(self, cls: rename_scopes.Binding) -> bool:
        """Whether code may run the test class and read its failures: the module names it but as a base."""
        reads = self.reads(cls, self.module.tree, ())
        return isinstance(reads, str) or any(not isinstance(self.parents[node], ast.ClassDef) for node, _ in reads)

    def searcher(self, old: str, new: str) -> str:
        """A string of a file that runs the module that may look for the label: it finds one of the two texts but not
        the other, as a part of it or as a regex, or it holds the words the edit takes out or puts in; "" when there
        is none. A string of one character, or of none but punctuation and blanks, is no search for a label."""
        words = [part for part in _changed_words(old, new) if len(part) > 1]
        for path, strings in self.runners:
            for string in strings:
                searches = len(string) > 1 and any(c.isalnum() for c in string)
                finds_one = searches and _finds(string, old) != _finds(string, new)
                if finds_one or any(part in string for part in words):
                    return f'{path} names the module and holds "{string}", which may look for the text'
        return ""

    def is_test_case(self, cls: rename_scopes.Binding) -> bool:
        """Whether every class the test class derives from is a repo class or unittest's TestCase itself, and none
        stands in a module that may read a failure."""
        for owner in self.hierarchy.mro(cls):
            node = self.hierarchy.node(owner)
            if node is None or node.keywords or node.decorator_list:
                return False
            if any(_declared(part) & FAILURE_READERS for part in ast.walk(self.index[owner.module].tree)):
                return False
            imports = rename_repo.external_imports(self.index, self.index[owner.module].tree)
            for base in node.bases:
                is_repo = self.hierarchy.base_class(owner.module, base) is not None
                if not is_repo and rename_repo.qualified_name(base, imports) not in TEST_CASES:
                    return False
        return True


def _first_line(node: ast.AST) -> str:
    """The start of a node's source, for a reason's text."""
    return ast.unparse(node).partition("\n")[0][:60]


def _spelled(node: ast.AST) -> set[str]:
    """Each name a name, an attribute or an import spells, so that an import's `as` hides none."""
    match node:
        case ast.Name(id=name) | ast.Attribute(attr=name):
            return {name}
        case ast.alias(name=name) | ast.ImportFrom(module=str(name)):
            return set(name.split("."))
    return set()


def _declared(node: ast.AST) -> set[str]:
    """Each name a node spells, or gives to a def, a class or a call's keyword."""
    match node:
        case ast.FunctionDef(name=name) | ast.AsyncFunctionDef(name=name) | ast.ClassDef(name=name):
            return {name}
        case ast.keyword(arg=str(name)):
            return {name}
    return _spelled(node)


def _last_name(node: ast.AST) -> str:
    """The name an attribute, or the function a call calls, ends on; "" for any other node."""
    function = node.func if isinstance(node, ast.Call) else node
    return function.id if isinstance(function, ast.Name) else getattr(function, "attr", "")


def _is_stored(node: ast.AST) -> bool:
    return isinstance(node, ast.Attribute) and isinstance(node.ctx, ast.Store)


def _is_text(node: ast.expr) -> bool:
    """Whether an expression is a text as written: a string, an f-string or a + of them."""
    if isinstance(node, ast.BinOp) and isinstance(node.op, ast.Add):
        return _is_text(node.left) and _is_text(node.right)
    return isinstance(node, ast.JoinedStr) or (isinstance(node, ast.Constant) and isinstance(node.value, str))


def _output_captures(node: ast.AST) -> set[str]:
    """The names by which a node may read the printed text, or put another object in the place of print, of a stream or
    of what a stream holds."""
    if isinstance(node, ast.Attribute) and isinstance(node.ctx, ast.Store):
        return {node.attr, _last_name(node.value)} & {"stdout", "stderr", "print"}
    return _spelled(node) & OUTPUT_CAPTURES


def _imported_names(module: rename_scopes.PyModule) -> set[str]:
    """Each dotted name the module's imports may load: a module, a name of one, the packages around it, and each of
    them beside the module, where a script or a relative import finds it."""
    names: set[str] = set()
    for node in ast.walk(module.tree):
        if isinstance(node, ast.Import):
            names |= {alias.name for alias in node.names}
        elif isinstance(node, ast.ImportFrom):
            source = f"{node.module}." if node.module else ""
            names |= {node.module or "", *(source + alias.name for alias in node.names)}
    parts = [name.split(".") for name in names if name]
    names = {".".join(p[:k]) for p in parts for k in range(1, len(p) + 1)}
    package = module.module.rpartition(".")[0]
    return names | {f"{package}.{name}" for name in names if package}


def _naming(module: rename_scopes.PyModule) -> re.Pattern[str]:
    """A path or a dotted name that ends on the module's name, or on a name in it, as one word of a string."""
    name = re.escape(module.module.rpartition(".")[2])
    return re.compile(rf"(?<!\S)[\w./-]*(?<!\w){name}(?:\.\w+)*(?!\S)")


def _runners(module: rename_scopes.PyModule, after: _SourceSide) -> list[tuple[str, list[str]]]:
    """Each file that can run the module and read what it prints, with its strings: the script of a gate row whose
    scope lists the module, and a file one of whose strings is the module's path or dotted name, or has it as a word
    where the file starts processes or holds no Python."""
    name, named = module.module.rpartition(".")[2], _naming(module)
    trees = {other.path: other.tree for other in after.index.values()}
    rows = _row_scripts(module.path, after.texts.get(rename_map.REGISTRY_FILE, ""))
    found: list[tuple[str, list[str]]] = []
    for path, text in sorted(after.texts.items()):
        if path == module.path or PROSE.search(path) or not (name in text or path in rows):
            continue
        strings = _strings_of(path, text, trees.get(path))
        runs = path not in trees or any(_spelled(node) & PROCESS_STARTERS for node in ast.walk(trees[path]))
        if path in rows or any(named.search(string) if runs else named.fullmatch(string) for string in strings):
            found.append((path, strings))
    return found


def _row_scripts(path: str, registry: str) -> frozenset[str]:
    """The words of the commands of the gate rows whose scope lists a path, the scripts that run it among them."""
    if not registry:
        return frozenset()
    rows = [row for row in rename_rows.registry_rows(registry) if rename_rows.holds(row, path)]
    commands = [row.get("command") or [] for row in json.loads(registry)["rows"]]
    return frozenset(word for row in rows for word in commands[row.index])


def _strings_of(path: str, text: str, tree: ast.Module | None) -> list[str]:
    """The strings a file's code holds: a module's constants but its docstrings, any other file's quoted texts outside
    its comments (rename_scan.file_segments)."""
    if tree is None:
        segments = rename_scan.file_segments(path, text)
        return [segment.text[start:end].strip("\"'`") for segment in segments for start, end in segment.bare]
    docstrings = _docstring_starts(text)
    return [
        node.value
        for node in ast.walk(tree)
        if isinstance(node, ast.Constant)
        and isinstance(node.value, str)
        and (node.lineno, node.col_offset) not in docstrings
    ]


def _changed_words(old: str, new: str) -> tuple[str, str]:
    """What each text holds between their common start and their common end, widened to whole words."""
    first = _common_start(old, new)
    last = _common_start(old[first:][::-1], new[first:][::-1])
    while first and _is_word_character(old[first - 1]):
        first -= 1
    while last and _is_word_character(old[len(old) - last]):
        last -= 1
    return old[first : len(old) - last], new[first : len(new) - last]


def _common_start(a: str, b: str) -> int:
    """How many characters the two texts share from their start."""
    return next((k for k, (x, y) in enumerate(zip(a, b, strict=False)) if x != y), min(len(a), len(b)))


def _is_word_character(character: str) -> bool:
    return character.isalnum() or character in "_-"


def _finds(string: str, text: str) -> tuple[bool, bool]:
    """Whether a string is a part of text, and whether it finds a match in it as a regex."""
    with warnings.catch_warnings(action="ignore"):
        try:
            return string in text, re.search(string, text) is not None
        except re.PatternError:
            return string in text, False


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
    """The lines of every non-literal attribute lookup, and the (line, column) of every literal name a lookup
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
