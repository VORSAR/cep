"""The Python rename proof's leftover scan outside .py files (S1.1c-12 design note v4 §2.10): each renamed object's
qualified spellings and a moved module's old path and dotted module, searched in every tracked text file that is not
a .py file (a .go file's comments excluded: they are reviewed, not scanned); and each distinctive old spelling,
searched whole word in the same files. Strings inside .py files are rename_strings.py's.
"""

import ast
import dataclasses
import json
import re

from gate.bench import renamecheck

QUALIFIED = "qualified"  # a dotted path, an alias-qualified or class-qualified spelling, an old path or module
DISTINCTIVE = "distinctive"  # an old spelling no other identifier token of the tracked Go and Python files shares
NETS_LINE = re.compile(r'^\s*"(?P<field>[A-Za-z_]+)":\s*(?P<value>".*")\s*,?\s*$')
NAME_DEFINITIONS = (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)


@dataclasses.dataclass(frozen=True)
class _Needle:
    text: str
    kind: str


@dataclasses.dataclass(frozen=True)
class _Segment:
    """One searchable piece of an after-side file: its text, its 1-based first line, and for a gate/nets.json value
    its net id and field (the value decoded)."""

    text: str
    line: int
    net: str = ""
    field: str = ""


def scan_refusals(
    before_index: dict[str, renamecheck.PyModule],
    after_texts: dict[str, str],
    rmap: renamecheck.RenameMap,
    resolved: list[tuple[int, renamecheck.Binding]],
) -> tuple[list[str], list[str]]:
    """The leftover refusals in every non-.py tracked text file of after_texts (path → text), in path and line order:
    `leftover <path>:<line>: "<old>" (<qualified|distinctive>)`. The second list holds the lines printed but not
    refused: `distinctive: <spelling>` or `scoped: <spelling> (<n> other uses)` per resolved entry, then `checked
    <path>:<line>: <old>` per hit in a checked document. A kept entry's occurrence is not a hit."""
    needles, report = _needles(before_index, after_texts, rmap, resolved)
    refused: list[str] = []
    checked: list[str] = []
    for path in sorted(after_texts):
        text = after_texts[path]
        if path.endswith(".py") or "\0" in text:
            continue
        for segment in _segments(path, text):
            for line, needle in _hits(segment, needles, path, rmap):
                if path in rmap.checked:
                    message, into = f"checked {path}:{line}: {needle.text}", checked
                else:
                    message, into = f'leftover {path}:{line}: "{needle.text}" ({needle.kind})', refused
                if message not in into:
                    into.append(message)
    return refused, report + checked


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
        return [_Segment(piece, text.count("\n", 0, offset) + 1) for offset, piece, _ in _go_pieces(text)]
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
        segments.append(_Segment(value.replace("\n", " "), number, net, match.group("field")))
    return segments


def _json_string(encoded: str) -> str | None:
    try:
        value = json.loads(encoded)
    except ValueError:
        return None
    return value if isinstance(value, str) else None


def _hits(
    segment: _Segment, needles: list[_Needle], path: str, rmap: renamecheck.RenameMap
) -> list[tuple[int, _Needle]]:
    """The needles' outermost occurrences in the segment that no kept entry names, by line and offset."""
    spans: list[tuple[int, int, _Needle]] = []
    for needle in needles:
        for k, at in enumerate(_word_occurrences(segment.text, needle.text)):
            if not _is_kept(segment, needle, k, at, path, rmap):
                spans.append((at, at + len(needle.text), needle))
    spans.sort(key=lambda span: (span[0], -span[1]))
    outer: list[tuple[int, int, _Needle]] = []
    for start, end, needle in spans:
        if not any(s <= start and end <= e for s, e, _ in outer):
            outer.append((start, end, needle))
    return [(segment.line + segment.text.count("\n", 0, start), needle) for start, _, needle in outer]


def _is_kept(segment: _Segment, needle: _Needle, k: int, at: int, path: str, rmap: renamecheck.RenameMap) -> bool:
    """A gate/nets.json kept entry names the k-th whole-word occurrence of the needle in its net's field; a source
    kept entry names the index-th occurrence of its text on its line, and the hit lies inside it."""
    line = segment.line + segment.text.count("\n", 0, at)
    for kept in rmap.kept:
        if kept.file != path:
            continue
        if kept.net:
            if kept.net == segment.net and kept.field == segment.field and kept.index == k:
                return True
            continue
        if kept.line != line:
            continue
        line_start = segment.text.rfind("\n", 0, at) + 1
        line_end = segment.text.find("\n", at)
        own_line = segment.text[line_start : len(segment.text) if line_end < 0 else line_end]
        starts = [m.start() for m in re.finditer(re.escape(kept.text), own_line)]
        if kept.index < len(starts):
            start = line_start + starts[kept.index]
            if start <= at and at + len(needle.text) <= start + len(kept.text):
                return True
    return False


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
