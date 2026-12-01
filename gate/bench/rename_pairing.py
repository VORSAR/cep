"""How a before-side text pairs with its after-side text under a rename map, shared by the Python rename proof's
rule modules (a leaf: it imports none of them): the old → new spelling pairs, the token rule that pairs two string
values run by run, and the line map that pairs each before line with its after line.

The token rule gives the same verdict and the same reason as the Go reference, tools/astequal/tokenrule.go, for every
input: the same three directive grammars (Go fmt, Python %, str.format), the same identifier slots, spacing compared
exactly inside a format directive (the owner's decision of 2026-11-30, 2) and, between runs elsewhere, free to change
in amount but not in presence (DA-9 as F-TOK rule 2 of the W1 fix round tightens it).
"""

import dataclasses
from collections.abc import Callable

from gate.bench import rename_map

# The format-directive grammars of design note §2.8 (NR-2).
GO_FMT_FLAGS = "+-# 0"
PYTHON_PERCENT_FLAGS = "#0- +"
PYTHON_PERCENT_LENGTHS = "hlL"
PYTHON_PERCENT_CONVERSIONS = "diouxXeEfFgGcrsa"
SPACING_CHARACTERS = " \t\r\n"  # what DA-9 collapses to one space between runs, outside format directives


# The token rule (design note §2.8).


@dataclasses.dataclass(frozen=True)
class TextSpan:
    """A range [start, end) of a string."""

    start: int
    end: int


@dataclasses.dataclass(frozen=True)
class _Directive:
    """One format directive's span and its identifier slot: the (key) of a Python %-directive or the field name of a
    str.format field (empty, at 0, when it has none)."""

    span: TextSpan
    slot: TextSpan = TextSpan(0, 0)


@dataclasses.dataclass(frozen=True)
class _MarkedText:
    """One side's decoded string and its format directives."""

    text: str
    directives: tuple[_Directive, ...]


def token_rule(before: str, after: str, pairs: dict[str, list[str]]) -> tuple[str, bool]:
    """The token rule of design note §2.8 (DA-3, NR-2, DA-9) on two decoded string values: after must be before with
    identifier runs renamed by pairs (old run → its new runs) and nothing else changed but the amount of spacing
    (spaces, tabs, CR, LF) between runs and outside format directives: the texts between runs, and before the first
    and after the last, must be equal once each maximal run of spacing is one space, so spacing may grow, shrink or
    change kind but never appear or vanish (F-TOK rule 2). Inside a format directive, as marked in either string,
    spacing must be equal character for character. At least one run must be renamed: an edit whose runs are all equal
    renames nothing and is refused (F-TOK rule 1, break-it P-E4), checked right after the runs' number and before the
    texts between them. A differing run is refused after a backslash or anywhere inside a format directive, except
    wholly inside an identifier slot. Returns ("", True) for a rename, else (the reason, False)."""
    before_runs, before_texts = split_identifier_runs(before)
    after_runs, after_texts = split_identifier_runs(after)
    if len(before_runs) != len(after_runs):
        return "runs differ in number", False
    if all(before[b.start : b.end] == after[a.start : a.end] for b, a in zip(before_runs, after_runs, strict=True)):
        return "renames nothing", False
    for b, a in zip(before_texts, after_texts, strict=True):
        if _collapse_spacing(before[b.start : b.end]) != _collapse_spacing(after[a.start : a.end]):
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
    before: _MarkedText, after: _MarkedText, b: TextSpan, a: TextSpan, pairs: dict[str, list[str]]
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


def _spacing_inside_directive_refusal(before: _MarkedText, after: _MarkedText, b: TextSpan, a: TextSpan) -> str:
    """Two texts between runs that are equal with spacing collapsed pair one to one, so their spacing gaps pair too;
    a gap inside a format directive of either string must be equal character for character."""
    bi, ai = b.start, a.start
    while True:
        before_gap = TextSpan(bi, _skip_characters_of(before.text, bi, SPACING_CHARACTERS))
        after_gap = TextSpan(ai, _skip_characters_of(after.text, ai, SPACING_CHARACTERS))
        if before.text[before_gap.start : before_gap.end] != after.text[after_gap.start : after_gap.end]:
            for side, gap in ((before, before_gap), (after, after_gap)):
                directive = _directive_holding_gap(side.directives, gap)
                if directive is not None:
                    span = directive.span
                    return "text inside a format directive differs " + side.text[span.start : span.end]
        if before_gap.end == b.end:
            return ""
        bi, ai = before_gap.end + 1, after_gap.end + 1


def _directive_holding_gap(directives: tuple[_Directive, ...], gap: TextSpan) -> _Directive | None:
    """The first directive that covers a character of the gap or, for an empty gap, holds the characters on both
    sides of it."""
    for d in directives:
        if d.span.start < gap.end and gap.start < d.span.end:
            return d
    return None


def split_identifier_runs(s: str) -> tuple[list[TextSpan], list[TextSpan]]:
    """The identifier runs ([A-Za-z_][A-Za-z0-9_]*) of s and the texts around them: one more text than runs."""
    runs: list[TextSpan] = []
    texts: list[TextSpan] = []
    last = i = 0
    while i < len(s):
        if not _is_identifier_start(s[i]):
            i += 1
            continue
        j = i + 1
        while j < len(s) and (_is_identifier_start(s[j]) or "0" <= s[j] <= "9"):
            j += 1
        runs.append(TextSpan(i, j))
        texts.append(TextSpan(last, i))
        last = i = j
    texts.append(TextSpan(last, len(s)))
    return runs, texts


def _is_identifier_start(c: str) -> bool:
    return c == "_" or "a" <= c <= "z" or "A" <= c <= "Z"


def _collapse_spacing(s: str) -> str:
    """s with each maximal run of spaces, tabs and line breaks replaced by one space (DA-9, F-TOK rule 2)."""
    collapsed: list[str] = []
    for c in s:
        if c not in SPACING_CHARACTERS:
            collapsed.append(c)
        elif not collapsed or collapsed[-1] != " ":  # a space in collapsed always stands for a whole run
            collapsed.append(" ")
    return "".join(collapsed)


def _is_after_backslash(s: str, run: TextSpan) -> bool:
    return run.start > 0 and s[run.start - 1] == "\\"


def _directive_enclosing_run(directives: tuple[_Directive, ...], run: TextSpan) -> _Directive | None:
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
        directives.append(_Directive(TextSpan(i, j)))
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
        return _Directive(TextSpan(i, j + 1))
    slot = TextSpan(0, 0)
    if _is_character_at_one_of(s, j, "("):
        end = _find_closing_paren(s, j)
        if end < 0:
            return None
        slot = TextSpan(j + 1, end - 1)
        j = end
    j = _skip_width_or_precision(s, _skip_characters_of(s, j, PYTHON_PERCENT_FLAGS))
    if _is_character_at_one_of(s, j, "."):
        j = _skip_width_or_precision(s, j + 1)
    if _is_character_at_one_of(s, j, PYTHON_PERCENT_LENGTHS):
        j += 1
    if not _is_character_at_one_of(s, j, PYTHON_PERCENT_CONVERSIONS):
        return None
    return _Directive(TextSpan(i, j + 1), slot)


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
    slot = TextSpan(i + 1, j)
    if s[j] == "!":
        j += 2  # '!' and its one conversion character
        if not _is_character_at_one_of(s, j, ":}"):
            return None
    if s[j] == ":":
        j = _find_str_format_spec_end(s, j + 1)
        if j < 0:
            return None
    return _Directive(TextSpan(i, j + 1), slot)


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


# The spelling pairs.


def dotted_module(path: str) -> str:
    """A .py file's dotted module; a package's __init__.py is the package's dotted name."""
    return path.removesuffix(".py").removesuffix("/__init__").replace("/", ".")


def rename_pairs(rmap: rename_map.RenameMap) -> dict[str, list[str]]:
    """The token rule's old → new pairs (design note §2.8, others.go's renamePairs): each go and py entry's last
    element and its to, each .py files move's differing dotted module parts, each .go → .go files move's differing
    path elements without the extension (tokenrule.go addFileMoveElements), each .go → .go or .py → .py move's stem
    tails (_add_stem_fragment_pairs), and each packages pair's differing path elements. One old spelling may have
    several targets, each listed once in map order."""
    pairs: dict[str, list[str]] = {}

    def add(old: str, to: str) -> None:
        if old != to and to not in pairs.setdefault(old, []):
            pairs[old].append(to)

    for entry in (*rmap.go, *rmap.py):
        add(entry.path.last(), entry.to)
    for move in rmap.files:
        if move.from_.endswith(".py"):
            _add_differing_elements(dotted_module(move.from_), dotted_module(move.to), ".", add)
        elif move.from_.endswith(".go") and move.to.endswith(".go"):
            _add_differing_elements(move.from_.removesuffix(".go"), move.to.removesuffix(".go"), "/", add)
        extension = move.from_[move.from_.rfind(".") :]
        if extension in (".go", ".py") and move.to.endswith(extension):
            stems = (path.rpartition("/")[2].removesuffix(extension) for path in (move.from_, move.to))
            _add_stem_fragment_pairs(*stems, add)
    for move in rmap.packages:
        _add_differing_elements(move.from_, move.to, "/", add)
    return pairs


def _add_stem_fragment_pairs(from_: str, to: str, add: Callable[[str, str], None]) -> None:
    """Pair each word-boundary tail of the old stem with the new stem's tail after the same shared head ("_out" →
    "_handoff" and "out" → "handoff" for zz_out → zz_handoff), so a literal turning a pattern or a fragment into the
    new name's form renames a pair; the edit scope then decides it (tokenrule.go addStemFragmentPairs)."""
    for i in range(min(len(from_), len(to))):
        if from_[:i] != to[:i]:
            return
        if from_[i] in "_-":
            add(from_[i:], to[i:])
            add(from_[i + 1 :], to[i + 1 :])


def _add_differing_elements(from_: str, to: str, separator: str, add: Callable[[str, str], None]) -> None:
    """Add each element of from_ that differs from to's element at the same place, both split on separator; paths of
    different lengths pair nothing."""
    from_elements, to_elements = from_.split(separator), to.split(separator)
    if len(from_elements) != len(to_elements):
        return
    for old, new in zip(from_elements, to_elements, strict=True):
        add(old, new)


# The line map.


def kept_line_map(before: str, after: str) -> dict[int, int]:
    """scankept.go's keptLineMap, the one line rule of both proofs' kept entries: each 1-based before line a longest
    common subsequence of the two texts' lines keeps maps to its after line, and inside each changed block of equal
    length on both sides its lines in order; a line of a changed block whose lengths differ maps to nothing."""
    b, a = before.split("\n"), after.split("\n")
    lines: dict[int, int] = {}
    previous_before = previous_after = -1
    for at_before, at_after in [*_line_pairs(b, a), (len(b), len(a))]:
        gap = at_before - previous_before - 1
        if gap == at_after - previous_after - 1:
            for k in range(1, gap + 1):
                lines[previous_before + k + 1] = previous_after + k + 1
        if at_before < len(b):
            lines[at_before + 1] = at_after + 1
        previous_before, previous_after = at_before, at_after
    return lines


def _line_pairs(b: list[str], a: list[str]) -> list[tuple[int, int]]:
    """linePairs: a longest common subsequence of the lines b and a as (before, after) index pairs, their common first
    and last lines taken whole."""
    prefix = 0
    while prefix < len(b) and prefix < len(a) and b[prefix] == a[prefix]:
        prefix += 1
    suffix = 0
    while suffix < len(b) - prefix and suffix < len(a) - prefix and b[-1 - suffix] == a[-1 - suffix]:
        suffix += 1
    pairs = [(i, i) for i in range(prefix)]
    pairs += _common_line_pairs(b[prefix : len(b) - suffix], a[prefix : len(a) - suffix], prefix)
    pairs += [(len(b) - k, len(a) - k) for k in range(suffix, 0, -1)]
    return pairs


def _common_line_pairs(b: list[str], a: list[str], base: int) -> list[tuple[int, int]]:
    """commonLinePairs: a longest common subsequence of b and a as (before, after) index pairs offset by base, ties
    broken as Go's (skip a before line first)."""
    width = len(a) + 1
    table = [0] * ((len(b) + 1) * width)
    for i in range(len(b) - 1, -1, -1):
        for j in range(len(a) - 1, -1, -1):
            if b[i] == a[j]:
                table[i * width + j] = table[(i + 1) * width + j + 1] + 1
            else:
                table[i * width + j] = max(table[(i + 1) * width + j], table[i * width + j + 1])
    pairs: list[tuple[int, int]] = []
    i = j = 0
    while i < len(b) and j < len(a):
        if b[i] == a[j]:
            pairs.append((base + i, base + j))
            i, j = i + 1, j + 1
        elif table[(i + 1) * width + j] >= table[i * width + j + 1]:
            i += 1
        else:
            j += 1
    return pairs
