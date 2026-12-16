"""The Python rename proof's other changed files: every path git diff names that the canonical compare does not read
is judged by exactly one row of the changed-file table (changed_file_rule), with the Go proof's texts
(tools/astequal/others.go). A Python map changes no Go-owned file (one language per map); gate/nets.json goes to rule
N (rename_nets), the law files to rule J (rename_lawfiles); a .md file is read by the reviewers, unless the code reads
it; anything else is rule T.
The adapter decodes git's output with replacement, so a changed non-.py path holding U+FFFD on a side is refused,
never compared."""

import ast
import dataclasses
import io
import re
import sys
import tokenize
import warnings
from collections.abc import Iterator

from gate.bench import rename_lawfiles, rename_map, rename_nets, rename_pairing, rename_scan, rename_strings

SIDECAR_FILE = "docs/sprints/s1-1c-12-renames.json"  # its strings, like a map's, never make a .md file data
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
PYTHON_ESCAPE = re.compile(
    r"""\\(?:(?P<octal>[0-7]{1,3})|(?:x(?=[0-9A-Fa-f]{2})|u(?=[0-9A-Fa-f]{4})|U(?=[0-9A-Fa-f]{8}))"""
    r"""(?P<digits>(?<=x)..|(?<=u)....|(?<=U)........)|N\{[^}\n]*\}|.)""",
    re.DOTALL,
)
PYTHON_BYTES_ESCAPE = re.compile(r"\\(?:(?P<octal>[0-7]{1,3})|x(?P<digits>[0-9A-Fa-f]{2})|.)", re.DOTALL)
PYTHON_SIMPLE_ESCAPES = dict(zip("abfnrtv\\'\"\n", [*"\a\b\f\n\r\t\v\\'\"", ""], strict=True))
RAW_FIELDS = re.compile(r"\{.*\}", re.DOTALL)  # every field of a raw f-string, and what is between them
ANY_CHARACTER = "\uffff"  # what a \\N{NAME} reads as: no character of a path
UNREADABLE_PYTHON = re.compile("\\A\ufeff|\\r(?!\\n)|\\x00")  # a byte order mark, a carriage return alone, a NUL
JSON_TOKEN = re.compile(r'"(?:[^"\\\n]|\\[^\n])*"?')
JSON_KEY_END = re.compile(r"[ \t\r\n]*:")
JSON_ESCAPE = re.compile(r"(?P<units>(?:\\u[0-9a-fA-F]{4})+)|\\.")
JSON_SIMPLE_ESCAPES = dict(zip('bfnrt"\\/', '\b\f\n\r\t"\\/', strict=True))

# The kinds of the changed-file table a Python map meets.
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


def is_map_path(path: str) -> bool:
    """Whether a repository path is a rename map: in a rename_map.MAP_DIRS directory, its base name that directory's
    pattern."""
    directory, _, base = path.rpartition("/")
    return any(directory + "/" == row.dir and row.name.fullmatch(base) for row in rename_map.MAP_DIRS)


def judge_other_files(
    before: dict[str, str],
    after: dict[str, str],
    rmap: rename_map.RenameMap,
    changed: frozenset[str],
    compare_python: rename_nets.PythonCompare,
) -> OtherFilesJudgement:
    """Each changed path by the one rule changed_file_rules picks, in path order, after the unpaired added or deleted
    paths (sorted). A path on one side only is judged by its kind's refusal or read line, never compared. compare_python
    is tie 2's compare for rule N (rename_nets.PythonCompare)."""
    paths = sorted(changed)
    map_path = next((p for p in paths if is_map_path(p)), "")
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
                before[path].encode(), after[path].encode(), before, after, rmap, GO_MODULE_PATH, compare_python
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
    """changed_file_rule for each changed path, with the table's .md row narrowed: a .md file whose repo path the
    before side's code reads is data, judged by rule T, not read by the reviewers."""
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
        if not any(path.startswith(row.dir) for row in rename_map.MAP_DIRS) and path != SIDECAR_FILE
        for string in _code_strings(path, text, markdown)
    ]
    return sorted(path for path in markdown if any(_holds_path(string, path) for string in strings))


def _holds_path(string: str, path: str) -> bool:
    """Whether a string of the code holds path, a \\N{NAME} in it standing for any one character."""
    if ANY_CHARACTER not in string:
        return path in string
    return re.search("".join(f"[{re.escape(c)}{ANY_CHARACTER}]" for c in path), string) is not None


def _code_strings(path: str, text: str, markdown: list[str]) -> Iterator[str]:
    """The string tokens (docstrings excluded) of a .py or .go file that holds a path of markdown or a backslash at
    all, each as it stands and decoded, or a .json file's texts outside its keys; none of another file."""
    if path.endswith(".json"):
        yield from _json_texts(text)
    elif not path.endswith((".py", ".go")) or not ("\\" in text or any(name in text for name in markdown)):
        return
    elif path.endswith(".py"):
        yield from _python_texts(text)
    else:
        for literal in _bare_texts(path, text):
            yield from (literal, _decoded_go_literal(literal))


def _python_texts(text: str) -> Iterator[str]:
    """Each string token of a Python module outside its docstrings, as it stands and decoded; a file Python cannot parse
    or tokenize, or that holds a byte order mark or a carriage return alone, is searched whole, its escapes decoded too
    (fail closed): the code may read what it names."""
    try:
        tokens = None if UNREADABLE_PYTHON.search(text) else [*_python_strings(text)]
    except SyntaxError, ValueError, tokenize.TokenError, RecursionError, MemoryError:
        tokens = None
    if tokens is None:
        yield from (text, PYTHON_ESCAPE.sub(_decoded_python_escape, text))
        return
    for token in tokens:
        yield from (token, _decoded_python_string(token))


def _python_strings(text: str) -> Iterator[str]:
    """The source text of each string token of a Python module outside its docstrings, an f-string or t-string whole,
    its fields' code included (as the Go proof's readPythonStrings)."""
    starts = [0, *(i + 1 for i, character in enumerate(text) if character == "\n")]
    docstrings = _docstring_spans(text)
    openings: list[int] = []
    for token in tokenize.generate_tokens(io.StringIO(text, newline="\n").readline):
        kind = tokenize.tok_name[token.type]
        start = starts[token.start[0] - 1] + token.start[1] if kind.endswith(("STRING", "_START")) else 0
        if kind in ("FSTRING_START", "TSTRING_START"):
            openings.append(start)
        elif kind in ("FSTRING_END", "TSTRING_END"):
            first = openings.pop()
            if not openings:
                yield text[first : starts[token.end[0] - 1] + token.end[1]]
        elif kind == "STRING" and not openings:
            place = (token.start[0], len(text[starts[token.start[0] - 1] : start].encode()))
            if not any(first <= place < last for first, last in docstrings):
                yield token.string


def _docstring_spans(text: str) -> list[tuple[tuple[int, int], tuple[int, int]]]:
    """Where each docstring of a module starts and ends, each a (line, UTF-8 column), the strings joined in it
    included: a docstring is what ast says."""
    bodies = [node.body for node in ast.walk(_parsed(text)) if isinstance(node, rename_strings.DOCSTRING_OWNERS)]
    return [
        ((value.lineno, value.col_offset), (value.end_lineno or 0, value.end_col_offset or 0))
        for body in bodies
        if body and isinstance(body[0], ast.Expr) and isinstance(value := body[0].value, ast.Constant)
        if isinstance(value.value, str)
    ]


def _parsed(text: str) -> ast.Module:
    """The syntax tree of a module's text, what Python only warns about accepted."""
    with warnings.catch_warnings(action="ignore"):
        return ast.parse(text)


def _decoded_python_string(token: str) -> str:
    """The value of a string token with its quotes, as the Go proof's decodedPythonBody reads it: an f-string's fields
    decoded with it; a raw string as it stands, but for what is between the first { and the last } of a raw f-string."""
    found = rename_strings.STRING_PREFIX.match(token)
    prefix, body = (found[0].lower(), token[found.end() :]) if found else ("", token)
    if "r" in prefix:
        if "f" not in prefix and "t" not in prefix:
            return body
        return RAW_FIELDS.sub(lambda fields: PYTHON_ESCAPE.sub(_decoded_python_escape, fields[0]), body)
    if "b" in prefix:
        decoded = PYTHON_BYTES_ESCAPE.sub(_decoded_python_escape, body)
        return decoded.encode("latin-1", "replace").decode(errors="replace")
    return PYTHON_ESCAPE.sub(_decoded_python_escape, body)


def _decoded_python_escape(found: re.Match[str]) -> str:
    """What one escape of a Python string stands for; a \\N{NAME} for any one character, one Python does not know for
    itself."""
    escape = found[0]
    if found["octal"]:
        code = int(found["octal"], 8)
        return chr(code & 0xFF if found.re is PYTHON_BYTES_ESCAPE else code)
    if found["digits"]:
        code = int(found["digits"], 16)
        return chr(code) if code <= sys.maxunicode else escape
    if escape.startswith("\\N{"):
        return ANY_CHARACTER
    return PYTHON_SIMPLE_ESCAPES.get(escape[1:], escape)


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


def _json_texts(text: str) -> Iterator[str]:
    """Each string token of a JSON text that is no key, as it stands and decoded, an unclosed one to its line's end,
    and the text between the tokens, which holds no path in a JSON text that is one value."""
    last = 0
    for found in JSON_TOKEN.finditer(text):
        yield text[last : found.start()]
        last = found.end()
        if JSON_KEY_END.match(text, last) is None:
            yield from (found[0], JSON_ESCAPE.sub(_decoded_json_escape, found[0]))
    yield text[last:]


def _decoded_json_escape(found: re.Match[str]) -> str:
    """The text one escape of a JSON string, or a run of its \\u escapes, stands for."""
    if found["units"]:
        return bytes.fromhex(found["units"].replace("\\u", "")).decode("utf-16-be", errors="replace")
    return JSON_SIMPLE_ESCAPES.get(found[0][1:], found[0])


def _bare_texts(path: str, text: str) -> Iterator[str]:
    """The leftover scan's bare spans of a Go file: its string literals."""
    for segment in rename_scan.file_segments(path, text):
        yield from (segment.text[start:end] for start, end in segment.bare)


def changed_file_rule(path: str, map_path: str) -> str:
    """The one row of the changed-file table that examines path under a Python map: a .py file is the canonical
    compare's; a golden or testdata file of the gate is Python-owned before any file kind; a Go-owned golden or testdata
    file, api/exports.golden and a .go file belong to a Go map."""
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
    before: dict[str, str], after: dict[str, str], rmap: rename_map.RenameMap, paths: list[str], map_path: str
) -> list[str]:
    """Each changed path on one side only that no files or packages entry pairs (a deleted path by an entry's from, an
    added one by its to); the map itself, and a new package's __init__.py that holds no code, are excepted. Sorted."""
    refused: list[str] = []
    for path in paths:
        if path == map_path or (path in before) == (path in after):
            continue
        if rename_map.starts_a_package(path, before, after):
            continue
        sides = [(move.from_ if path in before else move.to) for move in rmap.files]
        packages = [(move.from_ if path in before else move.to) for move in rmap.packages]
        if path not in sides and not any(path.startswith(p + "/") for p in packages):
            refused.append(f"{path} is added or deleted and no files or packages entry pairs it")
    return sorted(refused)


def compare_rule_t(path: str, before: str, after: str, rmap: rename_map.RenameMap) -> tuple[list[str], list[str]]:
    """Rule T: after must be before with path's literals entries applied, each
    located by its line or found once, each passing the token rule on the text between its quotes. Returns (the
    first differing after-side line, the exit-2 lines), as others.go's compareRuleT."""
    pairs = rename_pairing.rename_pairs(rmap)
    located: list[tuple[int, int, rename_map.LiteralEdit]] = []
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


def _apply_literals(before: str, located: list[tuple[int, int, rename_map.LiteralEdit]]) -> tuple[str, str]:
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
