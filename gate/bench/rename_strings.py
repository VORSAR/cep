"""The Python rename proof's strings (S1.1c-12 design note v4 §2.8, §3.6 "Strings"): the token rule, the string
constants that spell an old name, and the kept strings a non-literal lookup could reach.

The token rule gives the same verdict and the same reason as the Go reference, tools/astequal/tokenrule.go, for every
input: the same three directive grammars (Go fmt, Python %, str.format), the same identifier slots, spacing compared
exactly inside a format directive (the owner's decision of 2026-11-30, 2) and ignored between runs elsewhere (DA-9).
"""

import ast
import dataclasses
import io
import re
import tokenize

from gate.bench import rename_lawfiles, rename_scan, renamecheck
from gate.bench.rename_lookups import GETTER_FACTORIES, LOOKUP_BUILTINS

# The format-directive grammars of design note §2.8 (NR-2).
GO_FMT_FLAGS = "+-# 0"
PYTHON_PERCENT_FLAGS = "#0- +"
PYTHON_PERCENT_LENGTHS = "hlL"
PYTHON_PERCENT_CONVERSIONS = "diouxXeEfFgGcrsa"
SPACING_CHARACTERS = " \t\r\n"  # what DA-9 ignores between runs, outside format directives

# The tokens that hold string text: a whole string or bytes token, or one constant part of an f-string or t-string.
STRING_PART_TOKENS = frozenset({"STRING", "FSTRING_MIDDLE", "TSTRING_MIDDLE"})
STRING_PREFIX = re.compile(r"^[bBrRuUfFtT]*(?=[\"'])")  # a string token's prefix letters, before its quote
QUOTE_CHARACTERS = "\"'`"
IDENTIFIER_RUN = re.compile(r"[A-Za-z_][A-Za-z0-9_]*")
DEFINITIONS = (ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)
DOCSTRING_OWNERS = (ast.Module, *DEFINITIONS)
KEPT_LOOKUP_REASON = "a kept string there could name the renamed object"
EVERY_LINE = (1, 1 << 62)  # a bare scope's line range covering a whole module


@dataclasses.dataclass(frozen=True)
class _Span:
    """A range [start, end) of a string."""

    start: int
    end: int


@dataclasses.dataclass(frozen=True)
class _Directive:
    """One format directive's span and its identifier slot: the (key) of a Python %-directive or the field name of a
    str.format field (empty, at 0, when it has none)."""

    span: _Span
    slot: _Span = _Span(0, 0)


@dataclasses.dataclass(frozen=True)
class _MarkedText:
    """One side's decoded string and its format directives."""

    text: str
    directives: tuple[_Directive, ...]


def token_rule(before: str, after: str, pairs: dict[str, list[str]]) -> tuple[str, bool]:
    """The token rule of design note §2.8 (DA-3, NR-2, DA-9) on two decoded string values: after must be before with
    identifier runs renamed by pairs (old run → its new runs) and nothing else changed but spaces, tabs and line
    breaks between runs and outside format directives (inside one, as marked in either string, spacing must be equal
    too). A differing run is refused after a backslash or anywhere inside a format directive, except wholly inside an
    identifier slot. Returns ("", True) for a rename, else (the reason, False)."""
    before_runs, before_texts = _split_identifier_runs(before)
    after_runs, after_texts = _split_identifier_runs(after)
    if len(before_runs) != len(after_runs):
        return "runs differ in number", False
    for b, a in zip(before_texts, after_texts, strict=True):
        if _remove_spacing(before[b.start : b.end]) != _remove_spacing(after[a.start : a.end]):
            return "text between runs differs", False
    marked_before = _MarkedText(before, _mark_format_directives(before))
    marked_after = _MarkedText(after, _mark_format_directives(after))
    for b, a in zip(before_texts, after_texts, strict=True):
        reason = _spacing_inside_directive_refusal(marked_before, marked_after, b, a)
        if reason:
            return reason, False
    for b, a in zip(before_runs, after_runs, strict=True):
        reason = _differing_run_refusal(marked_before, marked_after, b, a, pairs)
        if reason:
            return reason, False
    return "", True


def _differing_run_refusal(
    before: _MarkedText, after: _MarkedText, b: _Span, a: _Span, pairs: dict[str, list[str]]
) -> str:
    """One run position: "" when the runs are equal, or differ as a pair of the map outside escapes and format
    directives; else the reason."""
    old_run, new_run = before.text[b.start : b.end], after.text[a.start : a.end]
    if old_run == new_run:
        return ""
    if new_run not in pairs.get(old_run, ()):
        return f"{old_run} → {new_run} is not a pair of the map"
    if _is_after_backslash(before.text, b) or _is_after_backslash(after.text, a):
        return "run after \\"
    for side, run in ((before, b), (after, a)):
        directive = _directive_enclosing_run(side.directives, run)
        if directive is not None:
            return "run inside a format directive " + side.text[directive.span.start : directive.span.end]
    return ""


def _spacing_inside_directive_refusal(before: _MarkedText, after: _MarkedText, b: _Span, a: _Span) -> str:
    """Two texts between runs whose non-spacing characters are equal pair one to one, so their spacing gaps pair too;
    a gap inside a format directive of either string must be equal character for character."""
    bi, ai = b.start, a.start
    while True:
        before_gap = _Span(bi, _skip_characters_of(before.text, bi, SPACING_CHARACTERS))
        after_gap = _Span(ai, _skip_characters_of(after.text, ai, SPACING_CHARACTERS))
        if before.text[before_gap.start : before_gap.end] != after.text[after_gap.start : after_gap.end]:
            for side, gap in ((before, before_gap), (after, after_gap)):
                directive = _directive_holding_gap(side.directives, gap)
                if directive is not None:
                    span = directive.span
                    return "text inside a format directive differs " + side.text[span.start : span.end]
        if before_gap.end == b.end:
            return ""
        bi, ai = before_gap.end + 1, after_gap.end + 1


def _directive_holding_gap(directives: tuple[_Directive, ...], gap: _Span) -> _Directive | None:
    """The first directive that covers a character of the gap or, for an empty gap, holds the characters on both
    sides of it."""
    for d in directives:
        if d.span.start < gap.end and gap.start < d.span.end:
            return d
    return None


def _split_identifier_runs(s: str) -> tuple[list[_Span], list[_Span]]:
    """The identifier runs ([A-Za-z_][A-Za-z0-9_]*) of s and the texts around them: one more text than runs."""
    runs: list[_Span] = []
    texts: list[_Span] = []
    last = i = 0
    while i < len(s):
        if not _is_identifier_start(s[i]):
            i += 1
            continue
        j = i + 1
        while j < len(s) and (_is_identifier_start(s[j]) or "0" <= s[j] <= "9"):
            j += 1
        runs.append(_Span(i, j))
        texts.append(_Span(last, i))
        last = i = j
    texts.append(_Span(last, len(s)))
    return runs, texts


def _is_identifier_start(c: str) -> bool:
    return c == "_" or "a" <= c <= "z" or "A" <= c <= "Z"


def _remove_spacing(s: str) -> str:
    """s without spaces, tabs and line breaks (DA-9)."""
    return "".join(c for c in s if c not in SPACING_CHARACTERS)


def _is_after_backslash(s: str, run: _Span) -> bool:
    return run.start > 0 and s[run.start - 1] == "\\"


def _directive_enclosing_run(directives: tuple[_Directive, ...], run: _Span) -> _Directive | None:
    """The first directive (by start) the run overlaps without lying wholly inside its identifier slot."""
    for d in directives:
        overlaps = d.span.start < run.end and run.start < d.span.end
        in_slot = d.slot.start <= run.start and run.end <= d.slot.end
        if overlaps and not in_slot:
            return d
    return None


def _mark_format_directives(s: str) -> tuple[_Directive, ...]:
    """Every format directive of s under all three grammars, sorted by start (Go fmt, then Python %, then
    str.format at the same start)."""
    directives = [*_mark_go_fmt_directives(s), *_mark_python_percent_directives(s), *_mark_str_format_fields(s)]
    return tuple(sorted(directives, key=lambda d: d.span.start))


def _mark_go_fmt_directives(s: str) -> list[_Directive]:
    """Go fmt directives: % [flags] [[n]] [width | * | [n]*] [. [precision | * | [n]*]] [[n]] verb, %% included. An
    argument index runs to the first ']' (fmt consumes a malformed index whole) or is the lone '[' when none
    follows."""
    directives: list[_Directive] = []
    i = 0
    while i < len(s):
        if s[i] != "%":
            i += 1
            continue
        j = _skip_width_or_precision(s, _skip_go_argument_index(s, _skip_characters_of(s, i + 1, GO_FMT_FLAGS)))
        if _is_character_at_one_of(s, j, "."):
            j = _skip_width_or_precision(s, _skip_go_argument_index(s, j + 1))
        j = _skip_go_argument_index(s, j)
        if j < len(s):
            j += 1
        directives.append(_Directive(_Span(i, j)))
        i = j
    return directives


def _is_character_at_one_of(s: str, j: int, characters: str) -> bool:
    return j < len(s) and s[j] in characters


def _skip_characters_of(s: str, j: int, characters: str) -> int:
    while _is_character_at_one_of(s, j, characters):
        j += 1
    return j


def _skip_go_argument_index(s: str, j: int) -> int:
    if not _is_character_at_one_of(s, j, "["):
        return j
    k = s.find("]", j)
    return k + 1 if k >= 0 else j + 1


def _skip_width_or_precision(s: str, j: int) -> int:
    """A width or precision: '*' or a run of digits."""
    if _is_character_at_one_of(s, j, "*"):
        return j + 1
    return _skip_characters_of(s, j, "0123456789")


def _mark_python_percent_directives(s: str) -> list[_Directive]:
    """Python %-directives: % [(key)] [flags] [width | *] [. precision | *] [length] conversion, %% included; the key
    is the identifier slot."""
    directives: list[_Directive] = []
    i = 0
    while i < len(s):
        directive = _parse_python_percent_directive(s, i) if s[i] == "%" else None
        if directive is None:
            i += 1
            continue
        directives.append(directive)
        i = directive.span.end
    return directives


def _parse_python_percent_directive(s: str, i: int) -> _Directive | None:
    j = i + 1
    if _is_character_at_one_of(s, j, "%"):
        return _Directive(_Span(i, j + 1))
    slot = _Span(0, 0)
    if _is_character_at_one_of(s, j, "("):
        end = _find_closing_paren(s, j)
        if end < 0:
            return None
        slot = _Span(j + 1, end - 1)
        j = end
    j = _skip_width_or_precision(s, _skip_characters_of(s, j, PYTHON_PERCENT_FLAGS))
    if _is_character_at_one_of(s, j, "."):
        j = _skip_width_or_precision(s, j + 1)
    if _is_character_at_one_of(s, j, PYTHON_PERCENT_LENGTHS):
        j += 1
    if not _is_character_at_one_of(s, j, PYTHON_PERCENT_CONVERSIONS):
        return None
    return _Directive(_Span(i, j + 1), slot)


def _find_closing_paren(s: str, j: int) -> int:
    """The index after the ')' matching the '(' at j, nesting counted; -1 when none closes it."""
    depth = 0
    for k in range(j, len(s)):
        if s[k] == "(":
            depth += 1
        elif s[k] == ")":
            depth -= 1
            if depth == 0:
                return k + 1
    return -1


def _mark_str_format_fields(s: str) -> list[_Directive]:
    """str.format fields: { field-name [! conversion] [: format-spec] }; {{ and }} are escapes. The field name is the
    identifier slot."""
    directives: list[_Directive] = []
    i = 0
    while i < len(s):
        if s.startswith("{{", i) or s.startswith("}}", i):
            i += 2
            continue
        directive = _parse_str_format_field(s, i) if s[i] == "{" else None
        if directive is None:
            i += 1
            continue
        directives.append(directive)
        i = directive.span.end
    return directives


def _parse_str_format_field(s: str, i: int) -> _Directive | None:
    j = _find_str_format_name_end(s, i + 1)
    if j < 0:
        return None
    slot = _Span(i + 1, j)
    if s[j] == "!":
        j += 2  # '!' and its one conversion character
        if not _is_character_at_one_of(s, j, ":}"):
            return None
    if s[j] == ":":
        j = _find_str_format_spec_end(s, j + 1)
        if j < 0:
            return None
    return _Directive(_Span(i, j + 1), slot)


def _find_str_format_name_end(s: str, j: int) -> int:
    """The index of the '!', ':' or '}' that ends the field name starting at j ('[' … ']' skipped whole); -1 when the
    name meets '{' or the string's end."""
    while j < len(s):
        match s[j]:
            case "!" | ":" | "}":
                return j
            case "{":
                return -1
            case "[":
                j = s.find("]", j)
                if j < 0:
                    return -1
        j += 1
    return -1


def _find_str_format_spec_end(s: str, j: int) -> int:
    """The index of the '}' that closes a format spec starting at j, nested '{' … '}' counted; -1 when none does."""
    depth = 0
    while j < len(s):
        if s[j] == "{":
            depth += 1
        elif s[j] == "}":
            if depth == 0:
                return j
            depth -= 1
        j += 1
    return -1


# The string scan (design note §3.6 "Strings"), the literals entries (§2.8) and the kept strings (§2.8, NR-3).


@dataclasses.dataclass(frozen=True)
class StringPart:
    """One string token, or one constant part of an f-string or t-string: its source text, its 1-based line, its
    span in the file's text, and whether it is a docstring."""

    text: str
    line: int
    span: _Span
    docstring: bool = False


@dataclasses.dataclass(frozen=True)
class _SourceSide:
    """One side of the compare: every module by dotted name, and every file's text by repo-relative path."""

    index: dict[str, renamecheck.PyModule]
    texts: dict[str, str]


def string_refusals(
    before_index: dict[str, renamecheck.PyModule],
    after_index: dict[str, renamecheck.PyModule],
    rmap: renamecheck.RenameMap,
    resolved: list[tuple[int, renamecheck.Binding]],
    before_texts: dict[str, str],
    after_texts: dict[str, str],
) -> list[str]:
    """The string refusals of design note §3.6 and §2.8, in order: each resolved py[] entry's old spelling left in an
    after-side string that is neither kept nor in a checked document, each .py literals entry not located, not inside
    one string token or not a rename under the token rule, each source kept entry not unchanged or in a module that
    performs a lookup its string could feed, and each one whose string spells no old name (scankept.go's
    unmatchedKeptRefusals: a stale entry must not pass silently)."""
    before = _SourceSide(before_index, before_texts)
    after = _SourceSide(after_index, after_texts)
    kept_refused, held = _kept_refusals(before, after, rmap)
    kept_parts = {(rmap.kept[i].file, part.span.start) for i, part in held.items()}
    refused = _spelled_refusals(before, after, rmap, resolved, kept_parts)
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
        parts.append(StringPart(text[start:end], token.start[0], _Span(start, end), key in docstrings))
    return parts


def _line_starts(text: str) -> list[int]:
    starts = [0]
    for line in text.splitlines(keepends=True):
        starts.append(starts[-1] + len(line))
    return starts


def _docstring_starts(text: str) -> set[tuple[int, int]]:
    """The (line, UTF-8 column) of every module, class and function docstring (docstrings count as comments)."""
    starts: set[tuple[int, int]] = set()
    for node in ast.walk(ast.parse(text)):
        if not (isinstance(node, DOCSTRING_OWNERS) and node.body and isinstance(first := node.body[0], ast.Expr)):
            continue
        if isinstance(first.value, ast.Constant) and isinstance(first.value.value, str):
            starts.add((first.value.lineno, first.value.col_offset))
    return starts


def _identifier_runs(part: StringPart) -> set[str]:
    return set(IDENTIFIER_RUN.findall(STRING_PREFIX.sub("", part.text, count=1)))


def _before_path(rmap: renamecheck.RenameMap, path: str) -> str:
    """The before-side path of an after-side file: a files move's from, else the path itself."""
    return next((move.from_ for move in rmap.files if move.to == path), path)


# The scan: every after-side string that spells an old name.


def _spelled_refusals(
    before: _SourceSide,
    after: _SourceSide,
    rmap: renamecheck.RenameMap,
    resolved: list[tuple[int, renamecheck.Binding]],
    kept_parts: set[tuple[str, int]],
) -> list[str]:
    hierarchy = renamecheck.Hierarchy(before.index)
    references = {name: renamecheck.references(before.index, name, hierarchy) for name in sorted(before.index)}
    parts = {
        name: [p for p in string_parts(after.texts[module.path]) if not p.docstring]
        for name, module in sorted(after.index.items())
    }
    refused: list[str] = []
    for i, binding in resolved:
        entry = rmap.py[i]
        key, old = f"{entry.module}:{entry.object}", binding.name
        scope = _bare_scope(hierarchy, after.index, references, binding)
        # the fixed set's .py drivers (§2.10): a driver naming the module only as a string is searched whole
        drivers = rename_scan.drivers_naming_module(before.index, before.texts, binding.module)
        for name, module in sorted(after.index.items()):
            if _before_path(rmap, module.path) in drivers:
                scope[name] = EVERY_LINE
        dotted = _dotted_pattern(binding)
        for name in sorted(after.index):
            path = after.index[name].path
            if path in rmap.checked:
                continue
            lines = scope.get(name)
            for part in parts[name]:
                bare = lines is not None and lines[0] <= part.line <= lines[1] and old in _identifier_runs(part)
                qualified = dotted is not None and dotted.search(part.text) is not None
                message = (
                    f'py[{i}]: {key}: "{old}" is spelled in a string at {path}:{part.line}; list it in literals or kept'
                )
                if (bare or qualified) and (path, part.span.start) not in kept_parts and message not in refused:
                    refused.append(message)
    return refused


def _dotted_pattern(binding: renamecheck.Binding) -> re.Pattern[str] | None:
    """The object's dotted spelling <module>.<scope…>.<old>, whole (a local has none)."""
    if binding.holder >= 0:
        return None
    dotted = ".".join((binding.module, *binding.scope, binding.name))
    return re.compile(rf"(?<![\w.]){re.escape(dotted)}(?!\w)")


def _bare_scope(
    hierarchy: renamecheck.Hierarchy,
    after_index: dict[str, renamecheck.PyModule],
    references: dict[str, dict[ast.expr, renamecheck.Reference]],
    binding: renamecheck.Binding,
) -> dict[str, tuple[int, int]]:
    """The after-side modules (and line range in each) whose strings the bare old spelling is searched in (design
    note §2.10, widened by the coordinator): a local's function; a module-level object's module and every module
    that refers to that module (an import of it, or a name or dotted reference into it); a member's module and every
    module that refers to its class or a class of its hierarchy, or has an unresolved attribute access of its old
    spelling."""
    if binding.holder >= 0:
        module = after_index.get(binding.module)
        node = module and _function_node(module.tree, binding.scope)
        return {binding.module: (node.lineno, node.end_lineno or node.lineno) if node else EVERY_LINE}
    scope = {binding.module: EVERY_LINE}
    for name, found in references.items():
        if any(_reaches(hierarchy, binding, value) for value in set(found.values())):
            scope[name] = EVERY_LINE
    return {name: lines for name, lines in scope.items() if name in after_index}


def _reaches(hierarchy: renamecheck.Hierarchy, binding: renamecheck.Binding, value: renamecheck.Reference) -> bool:
    """Whether a reference makes its module refer to the object's module (a module-level object) or to the object's
    class or hierarchy (a member)."""
    if not binding.scope:
        return value == renamecheck.RepoModule(binding.module) or (
            isinstance(value, renamecheck.Binding) and value.module == binding.module
        )
    if value == renamecheck.Unresolved(binding.name, "attribute"):
        return True
    if not isinstance(value, renamecheck.Binding):
        return False
    owner = renamecheck.Binding(binding.module, binding.scope[:-1], binding.scope[-1])
    classes = [value]
    if value.scope and value.holder < 0:
        classes.append(renamecheck.Binding(value.module, value.scope[:-1], value.scope[-1]))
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


def _literal_refusals(before: _SourceSide, rmap: renamecheck.RenameMap) -> list[str]:
    pairs = rename_lawfiles.rename_pairs(rmap)
    refused: list[str] = []
    for i, literal in enumerate(rmap.literals):
        if not literal.file.endswith(".py"):
            continue
        text = before.texts.get(_before_path(rmap, literal.file), "")
        start, message = locate_literal(i, literal, text)
        if not message:
            message = _outside_string_refusal(i, literal, text, start)
        if not message:
            reason, ok = token_rule(between_quotes(literal.from_), between_quotes(literal.to), pairs)
            if not ok:
                message = f'literals[{i}]: "{literal.from_}" → "{literal.to}" is not a rename under this map ({reason})'
        if message:
            refused.append(message)
    return refused


def locate_literal(i: int, literal: renamecheck.LiteralEdit, text: str) -> tuple[int, str]:
    """The literal's start offset in the before text: the one occurrence starting on its line, or the file's only
    occurrence when the line is absent (the Go reference's locateLiteral, message for message)."""
    starts: list[int] = []
    offset = text.find(literal.from_)
    while offset >= 0:
        if literal.line == 0 or text.count("\n", 0, offset) + 1 == literal.line:
            starts.append(offset)
        offset = text.find(literal.from_, offset + 1)
    at = f"{literal.file}:{literal.line}" if literal.line > 0 else literal.file
    if len(starts) == 1:
        return starts[0], ""
    if not starts:
        return 0, f'literals[{i}]: "{literal.from_}" not found in {at}'
    if literal.line > 0:
        return 0, f'literals[{i}]: "{literal.from_}" occurs {len(starts)} times at {at}'
    return 0, f'literals[{i}]: "{literal.from_}" occurs {len(starts)} times in {at}; give its line'


def _outside_string_refusal(i: int, literal: renamecheck.LiteralEdit, text: str, start: int) -> str:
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
    before: _SourceSide, after: _SourceSide, rmap: renamecheck.RenameMap
) -> tuple[list[str], dict[int, StringPart]]:
    """The kept refusals, and the after-side string part each .py kept entry holds, by the entry's index."""
    modules = {module.path: module for module in after.index.values()}
    refused: list[str] = []
    held: dict[int, StringPart] = {}
    for i, kept in enumerate(rmap.kept):
        if kept.file == renamecheck.NETS_FILE or not kept.file.endswith(".py"):
            continue
        before_text = before.texts.get(_before_path(rmap, kept.file), "")
        after_text = after.texts.get(kept.file, "")
        after_line = rename_scan.kept_line_map(before_text, after_text).get(kept.line)
        if after_line is None:
            # a line of a changed block whose line counts differ: the entry names nothing (scankept.go)
            refused.append(f"kept[{i}]: matches no occurrence of an old spelling at {kept.file}:{kept.line}")
            continue
        before_same = [p for p in string_parts(before_text) if p.line == kept.line and p.text == kept.text]
        after_same = [p for p in string_parts(after_text) if p.line == after_line and p.text == kept.text]
        if len(before_same) <= kept.index or len(after_same) <= kept.index:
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
    rmap: renamecheck.RenameMap, resolved: list[tuple[int, renamecheck.Binding]], held: dict[int, StringPart]
) -> list[str]:
    """Each held .py kept entry whose string holds no old spelling as a whole word: no renamed object's old name
    (its dotted spelling included) and no moved file's old path or module."""
    spellings = {binding.name for _, binding in resolved}
    moved = [move.from_ for move in rmap.files]
    moved += [renamecheck.module_of_path(path) for path in moved if path.endswith(".py")]
    refused: list[str] = []
    for i, part in sorted(held.items()):
        if spellings & _identifier_runs(part) or any(_whole_word(part.text, path) for path in moved):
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
