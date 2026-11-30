"""The Python rename proof's leftover scan outside .py files (S1.1c-12 design note v4 §2.10): each renamed object's
qualified spellings and a moved module's old path and dotted module, searched in every tracked text file that is not
a .py file (a .go file's comments excluded: they are reviewed, not scanned); and each distinctive old spelling,
searched whole word in the same files. Strings inside .py files are rename_strings.py's.
"""

import ast
import dataclasses
import json
import re

from gate.bench import rename_nets, renamecheck

QUALIFIED = "qualified"  # a dotted path, an alias-qualified or class-qualified spelling, an old path or module
DISTINCTIVE = "distinctive"  # an old spelling no other identifier token of the tracked Go and Python files shares
SCOPED = "scoped"  # an old spelling other identifiers share: never a hit here, but a kept entry may name it
WORD_RUN = re.compile(r"[A-Za-z0-9_]+")
NETS_LINE = re.compile(r'^\s*"(?P<field>[A-Za-z_]+)":\s*(?P<value>".*")\s*,?\s*$')
NAME_DEFINITIONS = (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)


@dataclasses.dataclass(frozen=True)
class _Needle:
    text: str
    kind: str


@dataclasses.dataclass(frozen=True)
class _Segment:
    """One searchable piece of an after-side file: its text, its 1-based first line, its offset in the file, and for a
    gate/nets.json value its net id and field (the value decoded)."""

    text: str
    line: int
    offset: int = 0
    net: str = ""
    field: str = ""


def scan_refusals(
    before_index: dict[str, renamecheck.PyModule],
    before_texts: dict[str, str],
    after_texts: dict[str, str],
    rmap: renamecheck.RenameMap,
    resolved: list[tuple[int, renamecheck.Binding]],
) -> tuple[list[str], list[str]]:
    """The leftover refusals in every non-.py tracked text file of after_texts (path → text), in path and line order:
    `leftover <path>:<line>: "<old>" (<qualified|distinctive>)`, then each kept entry of a non-.py file that names no
    occurrence of an old spelling (scankept.go's unmatchedKeptRefusals; a .py file's are rename_strings'). The second
    list holds the lines printed but not refused: `distinctive: <spelling>` or `scoped: <spelling> (<n> other uses)`
    per resolved entry, then `checked <path>:<line>: <old>` per hit in a checked document. A kept entry's occurrence
    is not a hit: before_texts (path → text at the before side) carry each entry to the after side."""
    needles, report = _needles(before_index, after_texts, rmap, resolved)
    before_nets = _nets_values(before_texts.get(renamecheck.NETS_FILE, ""))
    used: set[int] = set()
    refused: list[str] = []
    checked: list[str] = []
    for path in sorted(after_texts):
        text = after_texts[path]
        if path.endswith(".py") or "\0" in text:
            continue
        kept = _KeptOccurrences(path, before_texts.get(path, ""), text, rmap, before_nets)
        for segment in _segments(path, text):
            for line, needle in _hits(segment, needles, kept, used):
                if path in rmap.checked:
                    message, into = f"checked {path}:{line}: {needle.text}", checked
                else:
                    message, into = f'leftover {path}:{line}: "{needle.text}" ({needle.kind})', refused
                if message not in into:
                    into.append(message)
    return refused + _unmatched_kept_refusals(rmap, used), report + checked


def _unmatched_kept_refusals(rmap: renamecheck.RenameMap, used: set[int]) -> list[str]:
    """Each kept entry of a non-.py file that named no occurrence of an old spelling: a stale entry must not pass
    silently (scankept.go's texts)."""
    refused: list[str] = []
    for i, kept in enumerate(rmap.kept):
        if i in used or kept.file.endswith(".py"):
            continue
        if kept.file == renamecheck.NETS_FILE:
            refused.append(f"kept[{i}]: matches no occurrence in net {kept.net} {kept.field}")
        else:
            refused.append(f"kept[{i}]: matches no occurrence of an old spelling at {kept.file}:{kept.line}")
    return refused


# The needles (§2.10's table): qualified spellings per object and per moved file; the bare old spelling when
# distinctive.


def _needles(
    index: dict[str, renamecheck.PyModule],
    after_texts: dict[str, str],
    rmap: renamecheck.RenameMap,
    resolved: list[tuple[int, renamecheck.Binding]],
) -> tuple[list[_Needle], list[str]]:
    aliases = _module_aliases(index)
    hierarchy = renamecheck.Hierarchy(index)
    references = {name: renamecheck.references(index, name, hierarchy) for name in sorted(index)}
    needles: list[_Needle] = []
    report: list[str] = []
    for _, binding in resolved:
        if binding.holder < 0:
            path = (*binding.scope, binding.name)
            spellings = {".".join((binding.module, *path))}
            spellings.update(".".join((alias, *path)) for alias in aliases.get(binding.module, ()))
            if binding.scope:
                spellings.add(".".join(path))
            needles.extend(_Needle(s, QUALIFIED) for s in sorted(spellings))
        others = _other_python_uses(index, references, binding) + _go_identifier_uses(after_texts, binding.name)
        if others == 0:
            needles.append(_Needle(binding.name, DISTINCTIVE))
            report.append(f"distinctive: {binding.name}")
        else:
            needles.append(_Needle(binding.name, SCOPED))
            report.append(f"scoped: {binding.name} ({others} other uses)")
    for move in rmap.files:
        needles.append(_Needle(move.from_, QUALIFIED))
        if move.from_.endswith(".py"):
            needles.append(_Needle(renamecheck.module_of_path(move.from_), QUALIFIED))
    return needles, report


def _module_aliases(index: dict[str, renamecheck.PyModule]) -> dict[str, set[str]]:
    """Every name a tracked module is bound to by an import somewhere in the repo: `import a.b as x` and `from a
    import b [as x]` (a plain `import a.b` binds a, whose spelling is the dotted path)."""
    aliases: dict[str, set[str]] = {}
    for name in sorted(index):
        module = index[name]
        for node in ast.walk(module.tree):
            if isinstance(node, ast.Import):
                for alias in node.names:
                    if alias.asname:
                        aliases.setdefault(alias.name, set()).add(alias.asname)
            elif isinstance(node, ast.ImportFrom):
                base = _import_base(module, node)
                for alias in node.names:
                    dotted = f"{base}.{alias.name}" if base else alias.name
                    if dotted in index:
                        aliases.setdefault(dotted, set()).add(alias.asname or alias.name)
    return aliases


def _import_base(module: renamecheck.PyModule, node: ast.ImportFrom) -> str:
    """The absolute dotted module a from-import names (a relative one resolved against the importing module)."""
    base = node.module or ""
    if not node.level:
        return base
    package = module.module.split(".")
    if not module.path.endswith("/__init__.py"):
        package = package[:-1]
    package = package[: len(package) - node.level + 1]
    return ".".join([*package, base] if base else package)


# Distinctive (§2.10): every identifier token of the old spelling in every tracked .py file resolves to the object,
# and no tracked .go file holds it as an identifier token.


def _other_python_uses(
    index: dict[str, renamecheck.PyModule],
    references: dict[str, dict[ast.expr, renamecheck.Reference]],
    binding: renamecheck.Binding,
) -> int:
    """The identifier sites spelled like the object in every tracked .py file that are not the object: a name or
    attribute resolving elsewhere (or nowhere), a def or class, parameter, keyword argument, import name, global or
    nonlocal name, pattern capture, type parameter or exception name that does not declare it."""
    others = 0
    for name in sorted(index):
        module = index[name]
        found = references[name]
        for site, path in _identifier_sites(module.tree, binding.name):
            if not _is_own_site(module, found, site, path, binding):
                others += 1
    return others


def _identifier_sites(tree: ast.Module, spelling: str) -> list[tuple[ast.AST, tuple[str, ...]]]:
    """Every AST node that spells the identifier, with the def and class path it sits in."""
    sites: list[tuple[ast.AST, tuple[str, ...]]] = []

    def visit(node: ast.AST, path: tuple[str, ...]) -> None:
        for spelled in _spelled_names(node):
            if spelled == spelling:
                sites.append((node, path))
        inner = (*path, node.name) if isinstance(node, NAME_DEFINITIONS) else path
        for child in ast.iter_child_nodes(node):
            visit(child, inner)

    visit(tree, ())
    return sites


def _spelled_names(node: ast.AST) -> list[str]:
    match node:
        case ast.Name(id=name) | ast.Attribute(attr=name) | ast.arg(arg=name):
            return [name]
        case ast.FunctionDef(name=name) | ast.AsyncFunctionDef(name=name) | ast.ClassDef(name=name):
            return [name]
        case ast.keyword(arg=str() as name) | ast.ExceptHandler(name=str() as name):
            return [name]
        case ast.MatchAs(name=str() as name) | ast.MatchStar(name=str() as name):
            return [name]
        case ast.MatchMapping(rest=str() as name):
            return [name]
        case ast.TypeVar(name=name) | ast.ParamSpec(name=name) | ast.TypeVarTuple(name=name):
            return [name]
        case ast.MatchClass(kwd_attrs=names) | ast.Global(names=names) | ast.Nonlocal(names=names):
            return list(names)
        case ast.alias(name=dotted, asname=asname):
            return [*dotted.split("."), *([asname] if asname else [])]
        case ast.ImportFrom(module=str() as dotted):
            return dotted.split(".")
    return []


def _is_own_site(
    module: renamecheck.PyModule,
    found: dict[ast.expr, renamecheck.Reference],
    site: ast.AST,
    path: tuple[str, ...],
    binding: renamecheck.Binding,
) -> bool:
    """Whether the site names the object: a resolved reference, its own def or class statement, its own parameter,
    a from-import of it from its module, or a global statement in its module."""
    match site:
        case ast.Name() | ast.Attribute():
            return found.get(site) == binding
        case ast.FunctionDef() | ast.AsyncFunctionDef() | ast.ClassDef():
            return binding.holder < 0 and module.module == binding.module and path == binding.scope
        case ast.arg():
            return binding.holder == 0 and module.module == binding.module and path == binding.scope
        case ast.alias():
            return site.name == binding.name and not binding.scope and _imports_from(module, site, binding.module)
        case ast.Global():
            return not binding.scope and module.module == binding.module
    return False


def _imports_from(module: renamecheck.PyModule, alias: ast.alias, source: str) -> bool:
    for node in ast.walk(module.tree):
        if isinstance(node, ast.ImportFrom) and alias in node.names:
            return _import_base(module, node) == source
    return False


def _go_identifier_uses(after_texts: dict[str, str], spelling: str) -> int:
    """The identifier tokens spelled like the object in every tracked .go file (its code outside comments, strings
    and runes): a Python rename changes no Go identifier, so the after side's are the before side's."""
    uses = 0
    for path in sorted(after_texts):
        if path.endswith(".go"):
            for _, piece, code in _go_pieces(after_texts[path]):
                if code:
                    uses += len(_word_occurrences(piece, spelling))
    return uses


# The segments of an after-side file, and the hits in each.


def _segments(path: str, text: str) -> list[_Segment]:
    if path.endswith(".go"):
        return [_Segment(piece, text.count("\n", 0, offset) + 1, offset) for offset, piece, _ in _go_pieces(text)]
    if path == renamecheck.NETS_FILE:
        return _nets_segments(text)
    return [_Segment(text, 1)]


def _nets_segments(text: str) -> list[_Segment]:
    """gate/nets.json line by line, one "<field>": "<value>" per line: a net's field value decoded and carrying the
    net's id (the last "id" line above it) and its field; any other line as it stands."""
    segments: list[_Segment] = []
    net = ""
    for number, line in enumerate(text.split("\n"), start=1):
        match = NETS_LINE.match(line)
        value = _json_string(match.group("value")) if match else None
        if match is None or value is None:
            segments.append(_Segment(line, number))
            continue
        if match.group("field") == "id":
            net = value
        segments.append(_Segment(value.replace("\n", " "), number, net=net, field=match.group("field")))
    return segments


def _nets_values(text: str) -> dict[tuple[str, str], str]:
    """gate/nets.json's field values by (net id, field), read as _nets_segments reads them."""
    return {(s.net, s.field): s.text for s in _nets_segments(text) if s.net}


def _json_string(encoded: str) -> str | None:
    try:
        value = json.loads(encoded)
    except ValueError:
        return None
    return value if isinstance(value, str) else None


def _hits(
    segment: _Segment, needles: list[_Needle], kept: _KeptOccurrences, used: set[int]
) -> list[tuple[int, _Needle]]:
    """The needles' outermost occurrences in the segment that no kept entry names, by line and offset; an occurrence of
    any needle that a kept entry names marks the entry used (a scoped spelling's too: it is never a hit here)."""
    spans: list[tuple[int, int, _Needle]] = []
    for needle in needles:
        for at in _word_occurrences(segment.text, needle.text):
            entry = kept.entry_at(segment, needle, at)
            if entry >= 0:
                used.add(entry)
            elif needle.kind != SCOPED:
                spans.append((at, at + len(needle.text), needle))
    spans.sort(key=lambda span: (span[0], -span[1]))
    outer: list[tuple[int, int, _Needle]] = []
    for start, end, needle in spans:
        if not any(s <= start and end <= e for s, e, _ in outer):
            outer.append((start, end, needle))
    return [(segment.line + segment.text.count("\n", 0, start), needle) for start, _, needle in outer]


class _KeptOccurrences:
    """The kept entries of one after-side file (scankept.go): a gate/nets.json entry names the index-th whole-word
    occurrence of a needle in its net's field at the before side, carried to the after side by word position; a
    source entry's before line is carried by the line diff (rename_nets.source_line_map) and its token by its place
    among the line's string tokens."""

    def __init__(
        self, path: str, before: str, after: str, rmap: renamecheck.RenameMap, before_nets: dict[tuple[str, str], str]
    ) -> None:
        self.path, self.rmap, self.before_nets = path, rmap, before_nets
        self.ranges: list[tuple[int, int, int]] = []  # (start, end, entry) of each source entry's after-side token
        line_map: dict[int, int] | None = None
        for i, kept in enumerate(rmap.kept):
            if kept.file != path or path == renamecheck.NETS_FILE:
                continue
            if line_map is None:
                line_map = rename_nets.source_line_map(before, after)
            after_line = line_map.get(kept.line)
            if after_line is None:
                continue
            span = _kept_token(
                _string_tokens_on_line(path, before, kept.line), _string_tokens_on_line(path, after, after_line), kept
            )
            if span is not None:
                self.ranges.append((*span, i))

    def entry_at(self, segment: _Segment, needle: _Needle, at: int) -> int:
        """The index of the kept entry naming the occurrence at `at` of the needle in the segment; -1 when none."""
        entry = self._net_entry(segment, needle, at)
        if entry >= 0:
            return entry
        offset = segment.offset + at
        return next((i for start, end, i in self.ranges if start <= offset < end), -1)

    def _net_entry(self, segment: _Segment, needle: _Needle, at: int) -> int:
        """keptNetOccurrence: when the before and after values hold different numbers of words no entry names it."""
        if not segment.net or not any(k.net == segment.net for k in self.rmap.kept):
            return -1
        before_value = self.before_nets.get((segment.net, segment.field), "")
        occurrences = _word_occurrences(before_value, needle.text)
        if len(WORD_RUN.findall(before_value)) != len(WORD_RUN.findall(segment.text)):
            return -1
        words_before = len(WORD_RUN.findall(segment.text[:at]))
        for i, kept in enumerate(self.rmap.kept):
            if (
                kept.file == renamecheck.NETS_FILE
                and kept.net == segment.net
                and kept.field == segment.field
                and kept.index < len(occurrences)
                and len(WORD_RUN.findall(before_value[: occurrences[kept.index]])) == words_before
            ):
                return i
        return -1


def _kept_token(
    before_tokens: list[tuple[int, str]], after_tokens: list[tuple[int, str]], kept: renamecheck.KeptString
) -> tuple[int, int] | None:
    """keptToken: the after-side span of the index-th string token equal to the entry's text on the before line, at
    the same place among the after line's string tokens; None when the lines hold different numbers of string tokens
    or that token's text changed."""
    seen = 0
    for k, (_, text) in enumerate(before_tokens):
        if text != kept.text:
            continue
        if seen == kept.index:
            if len(after_tokens) != len(before_tokens) or after_tokens[k][1] != kept.text:
                return None
            return after_tokens[k][0], after_tokens[k][0] + len(kept.text)
        seen += 1
    return None


def _string_tokens_on_line(path: str, text: str, line: int) -> list[tuple[int, str]]:
    """stringTokensOnLine: (file offset, source text) of each string token on a 1-based line: a Go file's string
    literals starting there (runes are not strings), else the line's quoted spans before a '#' comment."""
    if path.endswith(".go"):
        return [
            (offset, piece)
            for offset, piece, code in _go_pieces(text)
            if not code and piece[0] in '"`' and text.count("\n", 0, offset) + 1 == line
        ]
    lines = text.split("\n")
    if not 1 <= line <= len(lines):
        return []
    start = sum(len(own) + 1 for own in lines[: line - 1])
    return [(start + s, lines[line - 1][s:e]) for s, e in _quoted_spans(lines[line - 1])]


def _quoted_spans(line: str) -> list[tuple[int, int]]:
    """textLineParts' spans: each '"' or "'" quoted span of the line before a '#' comment, a backslash escaping the
    character after it; a quote left open runs to the line's end."""
    spans: list[tuple[int, int]] = []
    i = 0
    while i < len(line):
        if line[i] == "#":
            break
        if line[i] in "\"'":
            end = i + 1
            while end < len(line) and line[end] != line[i]:
                end += 2 if line[end] == "\\" else 1
            end = min(end + 1, len(line))
            spans.append((i, end))
            i = end
            continue
        i += 1
    return spans


def _word_occurrences(text: str, needle: str) -> list[int]:
    """The offsets of needle in text as a whole word: an end of needle that is a word character ([A-Za-z0-9_]) does
    not touch another word character in text."""
    found: list[int] = []
    i = text.find(needle)
    while i >= 0:
        end = i + len(needle)
        start_ok = not _is_word(needle[0]) or i == 0 or not _is_word(text[i - 1])
        end_ok = not _is_word(needle[-1]) or end == len(text) or not _is_word(text[end])
        if start_ok and end_ok:
            found.append(i)
        i = text.find(needle, i + 1)
    return found


def _is_word(c: str) -> bool:
    return c == "_" or c.isascii() and c.isalnum()


def _go_pieces(text: str) -> list[tuple[int, str, bool]]:
    """A Go file split into (offset, piece, is code) outside comments: code runs, and string and rune literals
    (interpreted, raw, rune) as pieces of their own; // and /* */ comments dropped."""
    pieces: list[tuple[int, str, bool]] = []
    start = i = 0
    while i < len(text):
        if text.startswith(("//", "/*"), i):
            pieces.append((start, text[start:i], True))
            closing = "\n" if text[i + 1] == "/" else "*/"
            end = text.find(closing, i + 2)
            i = start = len(text) if end < 0 else end + (0 if closing == "\n" else 2)
        elif text[i] in "\"'`":
            pieces.append((start, text[start:i], True))
            end = _go_literal_end(text, i)
            pieces.append((i, text[i:end], False))
            i = start = end
        else:
            i += 1
    pieces.append((start, text[start:], True))
    return [piece for piece in pieces if piece[1]]


def _go_literal_end(text: str, start: int) -> int:
    """The offset just past the literal opening at start: a raw string to its closing backquote; an interpreted
    string or rune to its closing quote, a backslash escaping the character after it, or to its line's end."""
    quote = text[start]
    if quote == "`":
        end = text.find("`", start + 1)
        return len(text) if end < 0 else end + 1
    i = start + 1
    while i < len(text) and text[i] != "\n":
        if text[i] == "\\":
            i += 2
            continue
        if text[i] == quote:
            return i + 1
        i += 1
    return min(i, len(text))
