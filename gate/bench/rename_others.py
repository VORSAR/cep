"""The Python rename proof's other changed files (S1.1c-12 design note v4 §2.9, §3.8): every path git diff names that
the canonical compare does not read is judged by exactly one row of §2.9's table, with the Go proof's texts
(tools/astequal/others.go). A Python map changes no Go-owned file (one language per map); gate/nets.json goes to rule
N (rename_nets), the law files to rule J (rename_lawfiles); a .md file is read by the reviewers, unless the code reads
it; anything else is rule T.
The adapter decodes git's output with replacement, so a changed non-.py path holding U+FFFD on a side is refused,
never compared."""

import ast
import dataclasses
import io
import json
import re
import sys
import tokenize
import warnings
from collections.abc import Iterator

from gate.bench import rename_lawfiles, rename_nets, rename_pairing, rename_scan, rename_strings, renamecheck

MAP_DIR = "docs/sprints/s1-1c-12-renames/"
SIDECAR_FILE = "docs/sprints/s1-1c-12-renames.json"  # its strings, like a map's, never make a .md file data
MAP_NAME = re.compile(r"(TG|TP|L[1-6]|X)-[1-9][0-9]*\.json")
NETS_FILE = "gate/nets.json"
LAW_FILES = ("gate/law.json", "gate/registry.json", "tools/importcheck/rules.json")
EXPORTS_GOLDEN = "api/exports.golden"
GO_MODULE_PATH = "github.com/vorsar/cep"
REPLACEMENT_CHARACTER = "\ufffd"
GO_ESCAPE = re.compile(
    rb"""\\(?:(?P<octal>[0-3][0-7]{2})|x(?P<byte>[0-9a-fA-F]{2})|"""
    rb"""u(?P<short>[0-9a-fA-F]{4})|U(?P<long>[0-9a-fA-F]{8})|(?P<simple>[abfnrtv\\"]))"""
)
GO_SIMPLE_ESCAPES = bytes.maketrans(b"abfnrtv", b"\a\b\f\n\r\t\v")  # \\ and \" stand for themselves
ESCAPE_OR_QUOTE = re.compile(r'\\.|"', re.DOTALL)

# The kinds of §2.9's table a Python map meets.
THE_MAP = "the map"
COMPARED = "compared"
PYTHON_OWNED = "python-owned"
GO_OWNED = "go-owned"
RULE_N = "N"
RULE_J = "J"
READ_BY_REVIEWERS = "read"
RULE_T = "T"


@dataclasses.dataclass(frozen=True)
class OtherFilesJudgement:
    """The exit-2 lines, the differing lines (exit 1) and the "read by the reviewers" lines of the other files."""

    refused: tuple[str, ...]
    differ: tuple[str, ...]
    read: tuple[str, ...]


def judge_other_files(
    before: dict[str, str], after: dict[str, str], rmap: renamecheck.RenameMap, changed: frozenset[str]
) -> OtherFilesJudgement:
    """Each changed path by the one rule changed_file_rules picks, in path order, after the unpaired added or deleted
    paths (sorted). A path on one side only is judged by its kind's refusal or read line, never compared."""
    paths = sorted(changed)
    map_path = next((p for p in paths if p.startswith(MAP_DIR) and MAP_NAME.fullmatch(p.removeprefix(MAP_DIR))), "")
    refused = unpaired_paths(before, after, rmap, paths, map_path)
    differ: list[str] = []
    read: list[str] = []
    anchor = rename_lawfiles.PathFormsAnchor(GO_MODULE_PATH, frozenset(before))
    for path, kind in changed_file_rules(paths, map_path, before, after).items():
        if kind != COMPARED and (not_utf8 := not_utf8_refusals(path, before, after)):
            refused += not_utf8
        elif kind == READ_BY_REVIEWERS:
            read.append(f"read by the reviewers: {path}")
        elif kind == PYTHON_OWNED:
            refused.append(f"{path} is Python-owned; no Python test regenerates a file")
        elif kind == GO_OWNED:
            refused.append(f"{path}: a Python map cannot change it")
        elif kind == RULE_N and path in before and path in after:  # one side only: refused by unpaired_paths
            rule_differ, rule_refused = rename_nets.judge_nets(
                before[path].encode(), after[path].encode(), before, after, rmap, GO_MODULE_PATH
            )
            differ += rule_differ
            refused += rule_refused
        elif kind == RULE_J and path in before and path in after:  # one side only: refused by unpaired_paths
            rule_differ, rule_refused = rename_lawfiles.compare_rule_j(
                path, before[path].encode(), after[path].encode(), rmap, anchor
            )
            differ += rule_differ
            refused += rule_refused
        elif kind == RULE_T and path in before and path in after:  # one side only: refused by unpaired_paths
            rule_differ, rule_refused = compare_rule_t(path, before[path], after[path], rmap)
            differ += rule_differ
            refused += rule_refused
    return OtherFilesJudgement(tuple(refused), tuple(differ), tuple(read))


def changed_file_rules(
    changed: list[str], map_path: str, before: dict[str, str], after: dict[str, str]
) -> dict[str, str]:
    """changed_file_rule for each changed path, with §2.9's .md row narrowed (fix round F-OTHERS): a .md file whose
    repo path the before side's code reads is data, judged by rule T, not read by the reviewers."""
    kinds = {path: changed_file_rule(path, map_path) for path in changed}
    markdown = [path for path, kind in kinds.items() if kind == READ_BY_REVIEWERS]
    if not markdown:
        return kinds
    unchanged = {path: text for path, text in after.items() if path not in changed}  # the same text at both sides
    return kinds | dict.fromkeys(markdown_read_by_code(markdown, unchanged | before), RULE_T)


def markdown_read_by_code(markdown: list[str], texts: dict[str, str]) -> list[str]:
    """The paths of markdown (sorted) that the code of one side (path → text) holds, whole or as a part of a Go string
    token, of a Python string token that is not a docstring, or of a JSON string value, each as it stands or decoded;
    a comment or a JSON key never counts. The rename maps and their sidecar are excluded."""
    strings = [
        string
        for path, text in texts.items()
        if not path.startswith(MAP_DIR) and path != SIDECAR_FILE
        for string in _code_strings(path, text, markdown)
    ]
    return sorted(path for path in markdown if any(path in string for string in strings))


def _code_strings(path: str, text: str, markdown: list[str]) -> Iterator[str]:
    """The string tokens (docstrings excluded) of a .py or .go file that holds a path of markdown or a backslash at
    all, each as it stands and decoded, or the string values of a .json file; none of another file."""
    if path.endswith(".json"):
        yield from _json_string_values(path, text)
    elif not path.endswith((".py", ".go")) or not ("\\" in text or any(name in text for name in markdown)):
        return
    elif path.endswith(".py"):
        for constant, opening in _python_constants(text):
            yield from (constant, _decoded_python_constant(constant, opening))
    else:
        for literal in _bare_texts(path, text):
            yield from (literal, _decoded_go_literal(literal))


def _python_constants(text: str) -> Iterator[tuple[str, str]]:
    """Each whole string token (docstrings excluded) with "", and each constant of an f-string or t-string with its
    opening: the parts tokenize splits a constant into (after a \\N{NAME}, at a doubled brace) touch, and are joined."""
    joined: list[tuple[str, str]] = []
    joined_end = -1
    for part, opening in zip(rename_strings.string_parts(text), _part_openings(text), strict=True):
        if part.docstring:
            continue
        before_part = joined.pop()[0] if opening and part.span.start == joined_end else ""
        joined.append((before_part + part.text, opening))
        joined_end = part.span.end
    yield from joined


def _part_openings(text: str) -> Iterator[str]:
    """For each of string_parts' parts, in its order: the prefix and quote of the f-string or t-string the part is a
    constant of, or "" for a whole string token."""
    openings: list[str] = []
    for token in tokenize.generate_tokens(io.StringIO(text).readline):
        kind = tokenize.tok_name[token.type]
        if kind in ("FSTRING_START", "TSTRING_START"):
            openings.append(token.string)
        elif kind in ("FSTRING_END", "TSTRING_END"):
            openings.pop()
        elif kind in rename_strings.STRING_PART_TOKENS:
            yield "" if kind == "STRING" else openings[-1]


def _decoded_python_constant(text: str, opening: str) -> str:
    """The value Python gives a whole string token, or a constant of the f-string or t-string that opens with opening;
    the text itself when it does not decode."""
    if "r" in opening.lower():
        return text
    if opening:  # quote the constant as a string of its own; only its own quotes need an escape
        text = '"""' + ESCAPE_OR_QUOTE.sub(lambda found: '\\"' if found[0] == '"' else found[0], text) + '"""'
    try:
        with warnings.catch_warnings(action="ignore"):  # an unknown escape warns, and stays as it is
            decoded = ast.literal_eval(text)
    except ValueError, SyntaxError:
        return text
    return decoded.decode(errors="replace") if isinstance(decoded, bytes) else str(decoded)


def _decoded_go_literal(literal: str) -> str:
    """The value of a Go string literal (a raw one is its text); an escape Go does not know stays as it is."""
    if literal.startswith("`"):
        return literal
    return GO_ESCAPE.sub(_decoded_go_escape, literal.encode()).decode(errors="replace")


def _decoded_go_escape(found: re.Match[bytes]) -> bytes:
    """The bytes one escape of a Go interpreted string stands for."""
    digits = found.group(found.lastgroup or 0)
    match found.lastgroup:
        case "octal":
            return bytes([int(digits, 8)])
        case "byte":
            return bytes([int(digits, 16)])
        case "simple":
            return digits.translate(GO_SIMPLE_ESCAPES)
    code = int(digits, 16)
    return chr(code).encode(errors="surrogatepass") if code <= sys.maxunicode else found[0]


def _json_string_values(path: str, text: str) -> Iterator[str]:
    """Every string value of a JSON text, decoded, a repeated key's values all kept; of a text that is not one JSON
    value, every string token that is not a key, as it stands."""
    try:
        pending: list[object] = [json.loads(text, object_pairs_hook=lambda pairs: [value for _, value in pairs])]
    except ValueError, RecursionError:  # fail closed: read what can be read
        yield from _bare_texts(path, text)
        return
    while pending:
        value = pending.pop()
        if isinstance(value, str):
            yield value
        elif isinstance(value, list):
            pending.extend(value)


def _bare_texts(path: str, text: str) -> Iterator[str]:
    """The leftover scan's bare spans of a file: a Go file's string literals, a JSON text's string values."""
    for segment in rename_scan.file_segments(path, text):
        yield from (segment.text[start:end] for start, end in segment.bare)


def changed_file_rule(path: str, map_path: str) -> str:
    """The one row of §2.9's table that examines path under a Python map: a .py file is the canonical compare's; a
    golden or testdata file of the gate is Python-owned before any file kind; a Go-owned golden or testdata file,
    api/exports.golden and a .go file belong to a Go map."""
    golden_or_testdata = path.endswith(".golden") or "testdata" in path.split("/")
    if path == map_path:
        return THE_MAP
    if path.endswith(".py"):
        return COMPARED
    if path.startswith("gate/") and golden_or_testdata:
        return PYTHON_OWNED
    if golden_or_testdata or path == EXPORTS_GOLDEN or path.endswith(".go"):
        return GO_OWNED
    if path == NETS_FILE:
        return RULE_N
    if path in LAW_FILES:
        return RULE_J
    if path.endswith(".md"):
        return READ_BY_REVIEWERS
    return RULE_T


def not_utf8_refusals(path: str, before: dict[str, str], after: dict[str, str]) -> list[str]:
    """A refusal for each side whose text of path holds U+FFFD: the adapter decoded it with replacement, so two
    different byte strings may read as one text and the proof cannot compare them (fail closed)."""
    return [
        f"{path}: not UTF-8 at the {side} side; the proof cannot compare it"
        for side, texts in (("before", before), ("after", after))
        if REPLACEMENT_CHARACTER in texts.get(path, "")
    ]


def unpaired_paths(
    before: dict[str, str], after: dict[str, str], rmap: renamecheck.RenameMap, paths: list[str], map_path: str
) -> list[str]:
    """Each changed path on one side only that no files or packages entry pairs (a deleted path by an entry's from, an
    added one by its to); the map itself is excepted. Sorted."""
    refused: list[str] = []
    for path in paths:
        if path == map_path or (path in before) == (path in after):
            continue
        sides = [(move.from_ if path in before else move.to) for move in rmap.files]
        packages = [(move.from_ if path in before else move.to) for move in rmap.packages]
        if path not in sides and not any(path.startswith(p + "/") for p in packages):
            refused.append(f"{path} is added or deleted and no files or packages entry pairs it")
    return sorted(refused)


def compare_rule_t(path: str, before: str, after: str, rmap: renamecheck.RenameMap) -> tuple[list[str], list[str]]:
    """Rule T (§2.9, §2.8 "Other-language files"): after must be before with path's literals entries applied, each
    located by its line or found once, each passing the token rule on the text between its quotes. Returns (the
    first differing after-side line, the exit-2 lines), as others.go's compareRuleT."""
    pairs = rename_pairing.rename_pairs(rmap)
    located: list[tuple[int, int, renamecheck.LiteralEdit]] = []
    refused: list[str] = []
    for i, literal in enumerate(rmap.literals):
        if literal.file != path:
            continue
        offset, refusal = rename_strings.locate_literal(i, literal, before)
        if refusal:
            refused.append(refusal)
            continue
        located.append((offset, i, literal))
        between = rename_strings.between_quotes
        reason, ok = rename_pairing.token_rule(between(literal.from_), between(literal.to), pairs)
        if not ok:
            refused.append(
                f'literals[{i}]: "{literal.from_}" → "{literal.to}" is not a rename under this map ({reason})'
            )
    if refused:
        return [], refused
    if not located and before != after:
        return [], [f"{path} changed and is neither compared nor listed"]
    projected, refusal = _apply_literals(before, located)
    if refusal:
        return [], [refusal]
    line = _first_differing_line(projected, after)
    if line:
        return [f"{path}:{line}: differs from the before side with its literals applied"], []
    return [], []


def _apply_literals(before: str, located: list[tuple[int, int, renamecheck.LiteralEdit]]) -> tuple[str, str]:
    """before with each located literal replaced; two entries on overlapping text are refused."""
    pieces: list[str] = []
    last = 0
    previous = -1
    for offset, i, literal in sorted(located, key=lambda entry: entry[0]):
        if offset < last:
            return "", f'literals[{i}]: "{literal.from_}" overlaps literals[{previous}]'
        pieces += [before[last:offset], literal.to]
        last, previous = offset + len(literal.from_), i
    return "".join(pieces) + before[last:], ""


def _lines_after_newlines(text: str) -> list[str]:
    """text split after each "\\n" only (Go's bytes.SplitAfter), so the last element may be empty."""
    parts = text.split("\n")
    return [part + "\n" for part in parts[:-1]] + [parts[-1]]


def _first_differing_line(projected: str, after: str) -> int:
    """The 1-based after-side line where projected and after first differ; 0 when they are equal."""
    if projected == after:
        return 0
    projected_lines, after_lines = _lines_after_newlines(projected), _lines_after_newlines(after)
    for k in range(min(len(projected_lines), len(after_lines))):
        if projected_lines[k] != after_lines[k]:
            return k + 1
    return min(len(projected_lines), len(after_lines)) + 1
