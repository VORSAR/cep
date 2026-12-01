"""The Python rename proof's leftover scan outside .py files (S1.1c-12 design note v4 §2.10): each renamed object's
qualified spellings and a moved module's old path and dotted module, searched in every tracked text file that is not
a .py file (a .go file's comments excluded: they are reviewed, not scanned); each distinctive old spelling, searched
whole word in the same files; and each other old spelling, whole word, in the string values and code of its object's
fixed set (scanset.go's leftoverFixedSet). Strings inside .py files are rename_strings.py's.
"""

import ast
import dataclasses
import json
import posixpath
import re

from gate.bench import rename_glob, rename_map, rename_nets, rename_pairing, rename_scopes

QUALIFIED = "qualified"  # a dotted path, an alias-qualified or class-qualified spelling, an old path or module
DISTINCTIVE = "distinctive"  # an old spelling no other identifier token of the tracked Go and Python files shares
STRING = "string"  # an old spelling other identifiers share: a hit only in its object's fixed set's strings and code
PATTERN = "pattern"  # a glob pattern whose match a file move changes (decisions.md, S1.1c-12's PR 1 review, answer 5)
FRAGMENT = "fragment"  # a word-boundary fragment of a moved file's old base name its new one does not share
GLOB_TOKEN = re.compile(r"[A-Za-z0-9_.\-/*?\[\]^!\\]+")  # a run of name bytes, '/' and glob bytes (globTokens)
NOT_FRAGMENTS = (".go", ".py", "_", "-")
WORD_RUN = re.compile(r"[A-Za-z0-9_]+")
NETS_LINE = re.compile(r'^\s*"(?P<field>[A-Za-z_]+)":\s*(?P<value>".*")\s*,?\s*$')
DEFINITIONS = (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)
DRIVERS_DIR = "gate/proofs/drivers/"  # a driver naming a module's file or dotted path is in its objects' fixed sets
JSON_STRING = re.compile(r'"(?:[^"\\\n]|\\.)*"')
JSON_KEY_END = re.compile(r"\s*:")
SUBMODULE_STEP = re.compile(r"\.([A-Za-z_][A-Za-z0-9_]*)")


@dataclasses.dataclass(frozen=True)
class Needle:
    """One spelling the scan searches for; a string needle's fixed set holds the paths (a net as
    gate/nets.json#<id>) where it is a hit; to is its renamed object's new spelling ("" for a moved file's)."""

    text: str
    kind: str
    fixed: frozenset[str] = frozenset()
    to: str = ""
    moved_from: str = ""  # a moved file's old path when the needle is its old base name (fix round E-1)


@dataclasses.dataclass(frozen=True)
class Segment:
    """One searchable piece of an after-side file: its text, its 1-based first line, its offset in the file, for a
    gate/nets.json value its net id and field (the value decoded), and the spans of its text the bare old spelling is
    searched in (string values and code: not a JSON key, a Go comment or code, a '#' comment or Markdown)."""

    text: str
    line: int
    offset: int = 0
    net: str = ""
    field: str = ""
    bare: tuple[tuple[int, int], ...] = ()


def unmatched_kept_refusals(rmap: rename_map.RenameMap, used: set[int]) -> list[str]:
    """Each kept entry of a non-.py file that named no occurrence of an old spelling: a stale entry must not pass
    silently (scankept.go's texts)."""
    refused: list[str] = []
    for i, kept in enumerate(rmap.kept):
        if i in used or kept.file.endswith(".py"):
            continue
        if kept.file == rename_map.NETS_FILE:
            refused.append(f"kept[{i}]: matches no occurrence in net {kept.net} {kept.field}")
        else:
            refused.append(f"kept[{i}]: matches no occurrence of an old spelling at {kept.file}:{kept.line}")
    return refused


# The needles (§2.10's table): qualified spellings per object and per moved file; the bare old spelling, anywhere
# when distinctive, else in the object's fixed set.


def needles(
    index: dict[str, rename_scopes.PyModule],
    before_texts: dict[str, str],
    after_texts: dict[str, str],
    rmap: rename_map.RenameMap,
    resolved: list[tuple[int, rename_scopes.Binding]],
) -> tuple[list[Needle], list[str]]:
    aliases = module_aliases(index)
    hierarchy = rename_scopes.Hierarchy(index)
    references = {name: rename_scopes.references(index, name, hierarchy) for name in sorted(index)}
    needles: list[Needle] = []
    report: list[str] = []
    for i, binding in resolved:
        to = rmap.py[i].to
        if binding.holder < 0:
            path = (*binding.scope, binding.name)
            spellings = {".".join((binding.module, *path))}
            spellings.update(".".join((alias, *path)) for alias in aliases.get(binding.module, ()))
            if binding.scope:
                spellings.add(".".join(path))
            needles.extend(Needle(s, QUALIFIED, to=to) for s in sorted(spellings))
        others = _other_python_uses(index, references, binding) + _go_identifier_uses(after_texts, binding.name)
        if others == 0:
            needles.append(Needle(binding.name, DISTINCTIVE, to=to))
            report.append(f"distinctive: {binding.name}")
        else:
            fixed = _fixed_set(index, references, before_texts, rmap, binding)
            needles.append(Needle(binding.name, STRING, fixed, to=to))
            report.append(f"scoped: {binding.name} ({others} other uses)")
    for move in rmap.files:
        needles.append(Needle(move.from_, QUALIFIED))
        if move.from_.endswith(".py"):
            needles.append(Needle(rename_scopes.module_of_path(move.from_), QUALIFIED))
    needles.extend(needle for _, needle in moved_module_needles(rmap))
    needles.extend(base_name_needles(rmap))
    return needles, report


def base_name_needles(rmap: rename_map.RenameMap) -> list[Needle]:
    """Each moved file's old base name (with its extension), of kind string, searched in every file's bare spans as a
    whole path segment (fix round E-1; the Go proof's baseNameForm), then its pattern needle (text the old base name)
    and its fragment needles (patternForm, fragmentForms); none when the move keeps the base name."""
    needles: list[Needle] = []
    for move in rmap.files:
        old, new = (path.rpartition("/")[2] for path in (move.from_, move.to))
        if old != new:
            needles.append(Needle(old, STRING, to=new, moved_from=move.from_))
            needles.append(Needle(old, PATTERN, to=new, moved_from=move.from_))
            needles.extend(Needle(f, FRAGMENT, to=new, moved_from=move.from_) for f in fragment_texts(old, new))
    return needles


def fragment_texts(old: str, new: str) -> list[str]:
    """The word-boundary fragments of an old base name the new one does not share, in boundaryFragments' order
    without repeats: its suffixes starting with '_' or '-' or right after one that new does not end with, and its
    stem's prefixes ending with '_' or '-' or right before one that new does not start with; never "", the stem,
    ".go"/".py" alone, "_" or "-" (fragmentForms)."""
    stem = old.removesuffix(".go").removesuffix(".py")
    fragments: list[str] = []
    for i, c in enumerate(old):
        if c not in "_-":
            continue
        found = [old[i:], old[i + 1 :]] if not new.endswith(old[i:]) else []
        if i < len(stem) and not new.startswith(stem[: i + 1]):
            found += [stem[: i + 1], stem[:i]]
        for fragment in found:
            if fragment and fragment != stem and fragment not in NOT_FRAGMENTS and fragment not in fragments:
                fragments.append(fragment)
    return fragments


def needle_spans(text: str, needle: Needle) -> list[tuple[int, int]]:
    """A needle's occurrences in text as (start, end) spans: a pattern's and a fragment's by their own rules, any
    other needle's at needle_occurrences' offsets, its text long (needleSpans)."""
    if needle.kind == PATTERN:
        return _pattern_spans(text, needle)
    if needle.kind == FRAGMENT:
        return _fragment_spans(text, needle.text)
    return [(at, at + len(needle.text)) for at in needle_occurrences(text, needle)]


def _pattern_spans(text: str, needle: Needle) -> list[tuple[int, int]]:
    """The spans of text's glob tokens (a run of name bytes, '/' and glob bytes holding '*', '?' or '[') whose name
    pattern after the last '/' matches exactly one of the old and new base names, the directory spelled before the
    name pattern agreeing with the old one as base_name_occurrences reads it (patternSpans)."""
    directory = needle.moved_from.rpartition("/")[0] or "."
    spans: list[tuple[int, int]] = []
    for token in GLOB_TOKEN.finditer(text):
        start, end = token.span()
        if not any(c in "*?[" for c in token.group()):
            continue
        name = start + token.group().rfind("/") + 1
        if rename_glob.pattern_match_differs(text[name:end], needle.text, needle.to) and _same_trailing_segments(
            _spelled_directory(text, name), directory
        ):
            spans.append((start, end))
    return spans


def _fragment_spans(text: str, fragment: str) -> list[tuple[int, int]]:
    """The spans where text holds the fragment as a whole string: all of text, or one same quote byte on each side
    (fragmentSpans)."""
    spans: list[tuple[int, int]] = []
    at = text.find(fragment)
    while at >= 0:
        end = at + len(fragment)
        whole = at == 0 and end == len(text)
        if whole or at > 0 and end < len(text) and text[at - 1] == text[end] and text[end] in "\"'`":
            spans.append((at, end))
        at = text.find(fragment, at + 1)
    return spans


def needle_occurrences(text: str, needle: Needle) -> list[int]:
    """The needle's offsets in text: a moved file's base name as a whole path segment (rename_strings'
    base_name_occurrences, the test the .py strings share), any other needle as a whole word."""
    if needle.moved_from:
        directory, _, base = needle.moved_from.rpartition("/")
        return [found.start() for found in base_name_occurrences(text, directory or ".", base)]
    return word_occurrences(text, needle.text)


def moved_module_needles(rmap: rename_map.RenameMap) -> list[tuple[int, Needle]]:
    """Each files entry renaming a Python module's bare name (its path's base name without .py), with that name's
    needle: a hit only in the map's scan list, each scanned path under both its names when the file moved (F-PKG-PY;
    rename_strings searches the same needles in .py strings)."""
    other_side = {move.from_: move.to for move in rmap.files} | {move.to: move.from_ for move in rmap.files}
    fixed = frozenset((*rmap.scan, *(other_side[path] for path in rmap.scan if path in other_side)))
    needles: list[tuple[int, Needle]] = []
    for i, move in enumerate(rmap.files):
        old, new = (path.rpartition("/")[2].removesuffix(".py") for path in (move.from_, move.to))
        if move.from_.endswith(".py") and old != new:
            needles.append((i, Needle(old, STRING, fixed, to=new)))
    return needles


def _fixed_set(
    index: dict[str, rename_scopes.PyModule],
    references: dict[str, dict[ast.expr, rename_scopes.Reference]],
    before_texts: dict[str, str],
    rmap: rename_map.RenameMap,
    binding: rename_scopes.Binding,
) -> frozenset[str]:
    """§2.10's fixed set of one renamed object, Python form (scanset.go's leftoverFixedSet), at the before side: the
    map's scan paths; the declaring module's file and, unless the object is a local, every module file referencing
    it; each net (gate/nets.json#<id>) whose mutation names the declaring module's file or a referencing file, or
    whose py test lies in the declaring module; each driver under gate/proofs/drivers/ spelling, as a string, the
    module's file path or its dotted path."""
    declared = index[binding.module].path
    referencing = {index[name].path for name in sorted(references) if binding in references[name].values()}
    referencing.add(declared)
    fixed = {*rmap.scan, declared}
    if binding.holder < 0:
        fixed.update(referencing)
    nets = before_texts.get(rename_map.NETS_FILE, "").encode()
    for net_id, paths, py in rename_nets.net_plantings(nets):
        if any(p in referencing for p in paths) or py == binding.module or py.startswith(binding.module + "."):
            fixed.add(f"{rename_map.NETS_FILE}#{net_id}")
    fixed.update(drivers_naming_module(index, before_texts, binding.module))
    return frozenset(fixed)


def drivers_naming_module(
    index: dict[str, rename_scopes.PyModule], before_texts: dict[str, str], module: str
) -> set[str]:
    """The fixed set's drivers part (shared by the scan and rename_strings' .py drivers): each file under
    gate/proofs/drivers/ at the before side that spells, as a string, the module's file path or its dotted path."""
    declared = index[module].path
    return {
        path
        for path in sorted(before_texts)
        if path.startswith(DRIVERS_DIR)
        and any(_names_module(value, declared, module, index) for value in _driver_strings(path, before_texts[path]))
    }


def _driver_strings(path: str, text: str) -> list[str]:
    """A driver's string values (scanset.go's driverStrings): a Go file's string literals without their quotes, any
    other file's quoted spans before a '#' comment without their quotes."""
    if path.endswith(".go"):
        return [piece[1:-1] for _, piece, code in _go_pieces(text) if not code and piece[0] in '"`']
    return [line[start:end].strip("\"'") for line in text.split("\n") for start, end in _text_line_parts(line)[1]]


def _names_module(value: str, declared: str, module: str, index: dict[str, rename_scopes.PyModule]) -> bool:
    """Whether a driver's string names the module (scanset.go's namesPackage, Python form): its file path, or its
    dotted path as a whole word not continued into a submodule the before side holds."""
    if posixpath.normpath(value) == declared:
        return True
    for at in word_occurrences(value, module):
        step = SUBMODULE_STEP.match(value, at + len(module))
        if step is None or f"{module}.{step.group(1)}" not in index:
            return True
    return False


def module_aliases(index: dict[str, rename_scopes.PyModule]) -> dict[str, set[str]]:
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


def imported_references(index: dict[str, rename_scopes.PyModule], name: str) -> set[rename_scopes.Reference]:
    """What the module's import statements name, used by its code or not: each repo module, and each name a
    from-import takes from one."""
    found: set[rename_scopes.Reference] = set()
    for node in ast.walk(index[name].tree):
        if isinstance(node, ast.Import):
            found.update(rename_scopes.RepoModule(alias.name) for alias in node.names if alias.name in index)
        elif isinstance(node, ast.ImportFrom) and (base := _import_base(index[name], node)):
            modules = [base, *(f"{base}.{alias.name}" for alias in node.names)]
            found.update(rename_scopes.RepoModule(module) for module in modules if module in index)
            if base in index:
                found.update(rename_scopes.Binding(base, (), alias.name) for alias in node.names)
    return found


def _import_base(module: rename_scopes.PyModule, node: ast.ImportFrom) -> str:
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
    index: dict[str, rename_scopes.PyModule],
    references: dict[str, dict[ast.expr, rename_scopes.Reference]],
    binding: rename_scopes.Binding,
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
        inner = (*path, node.name) if isinstance(node, DEFINITIONS) else path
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
    module: rename_scopes.PyModule,
    found: dict[ast.expr, rename_scopes.Reference],
    site: ast.AST,
    path: tuple[str, ...],
    binding: rename_scopes.Binding,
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


def _imports_from(module: rename_scopes.PyModule, alias: ast.alias, source: str) -> bool:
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
                    uses += len(word_occurrences(piece, spelling))
    return uses


# The segments of an after-side file, and the hits in each.


def file_segments(path: str, text: str) -> list[Segment]:
    """leftoverSegments' kinds: a Go file's code and literals outside comments (its string literals bare); a
    gate/nets.json line by line; a JSON file whole (its string values bare, not its keys); a Markdown file whole (not
    bare); any other text file whole (each line's code before a '#' comment bare)."""
    if path.endswith(".go"):
        return [
            Segment(piece, text.count("\n", 0, offset) + 1, offset, bare=_go_string_span(piece, code))
            for offset, piece, code in _go_pieces(text)
        ]
    if path == rename_map.NETS_FILE:
        return _nets_segments(text)
    if path.endswith(".json"):
        return [Segment(text, 1, bare=_json_value_spans(text))]
    if path.endswith(".md"):
        return [Segment(text, 1)]
    return [Segment(text, 1, bare=_code_spans(text))]


def _go_string_span(piece: str, code: bool) -> tuple[tuple[int, int], ...]:
    return () if code or piece[0] == "'" else ((0, len(piece)),)


def _json_value_spans(text: str) -> tuple[tuple[int, int], ...]:
    """The spans of a JSON text's string tokens that are not object keys (a key is followed by ':')."""
    return tuple(
        (found.start(), found.end())
        for found in JSON_STRING.finditer(text)
        if JSON_KEY_END.match(text, found.end()) is None
    )


def _code_spans(text: str) -> tuple[tuple[int, int], ...]:
    """Each line's code before a '#' comment outside quotes (textLineParts' code), as spans of the text."""
    spans: list[tuple[int, int]] = []
    start = 0
    for line in text.split("\n"):
        spans.append((start, start + _text_line_parts(line)[0]))
        start += len(line) + 1
    return tuple(spans)


def _nets_segments(text: str) -> list[Segment]:
    """gate/nets.json line by line, one "<field>": "<value>" per line: a net's field value decoded and carrying the
    net's id (the last "id" line above it) and its field; any other line as it stands."""
    segments: list[Segment] = []
    net = ""
    for number, line in enumerate(text.split("\n"), start=1):
        match = NETS_LINE.match(line)
        value = _json_string(match.group("value")) if match else None
        if match is None or value is None:
            segments.append(Segment(line, number, bare=_json_value_spans(line)))
            continue
        if match.group("field") == "id":
            net = value
        value = value.replace("\n", " ")
        segments.append(Segment(value, number, net=net, field=match.group("field"), bare=((0, len(value)),)))
    return segments


def nets_values(text: str) -> dict[tuple[str, str], str]:
    """gate/nets.json's field values by (net id, field), read as _nets_segments reads them."""
    return {(s.net, s.field): s.text for s in _nets_segments(text) if s.net}


def _json_string(encoded: str) -> str | None:
    try:
        value = json.loads(encoded)
    except ValueError:
        return None
    return value if isinstance(value, str) else None


def hits(
    path: str, segment: Segment, needles: list[Needle], kept: KeptOccurrences, used: set[int]
) -> list[tuple[int, Needle, str]]:
    """The needles' outermost occurrences in the segment of the file at path that no kept entry names, by line and
    offset, each with its line and the text it spans (a pattern's or fragment's token); an occurrence of any needle
    that a kept entry names marks the entry used (a string needle's too, wherever it lies). A pattern token written
    for the new name (written_for_new_name) is no occurrence."""
    spans: list[tuple[int, int, Needle]] = []
    for needle in needles:
        for at, end in needle_spans(segment.text, needle):
            if written_for_new_name(needle, segment.text[at:end], kept.before):
                continue
            entry = kept.entry_at(segment, needle, at)
            if entry >= 0:
                used.add(entry)
            elif needle_applies(needle, path, segment, at, end):
                spans.append((at, end, needle))
    return [
        (segment.line + segment.text.count("\n", 0, start), needle, segment.text[start:end])
        for start, end, needle in outermost_spans(spans)
    ]


def outermost_spans(spans: list[tuple[int, int, Needle]]) -> list[tuple[int, int, Needle]]:
    """The spans no other span holds, by offset (the longest first at one offset), each with its needle."""
    outer: list[tuple[int, int, Needle]] = []
    for start, end, needle in sorted(spans, key=lambda span: (span[0], -span[1])):
        if not any(s <= start and end <= e for s, e, _ in outer):
            outer.append((start, end, needle))
    return outer


def written_for_new_name(needle: Needle, token: str, before_text: str) -> bool:
    """Whether a pattern token matching the new base name but not the old one is absent from the file's before side
    (before_text): the change wrote it for the moved file, so no query the before side ran changes its match; a token
    the before side holds too is a file entering it (writtenForNewName, GLOB-GO deviation 1)."""
    return needle.kind == PATTERN and rename_glob.token_matches_name(token, needle.to) and token not in before_text


def base_name_occurrences(text: str, directory: str, base: str) -> list[re.Match[str]]:
    """Each whole-segment occurrence of base in text whose spelled directory agrees with directory (the .py strings,
    rename_strings, share it, so the two scans cannot disagree)."""
    return [
        found
        for found in re.finditer(rf"(?<![A-Za-z0-9_.\-]){re.escape(base)}(?![A-Za-z0-9_.\-])", text)
        if _same_trailing_segments(_spelled_directory(text, found.start()), directory)
    ]


def _spelled_directory(text: str, at: int) -> str:
    """The directory text spells just before offset at: the run of name bytes and '/' ending there, without its
    trailing '/', then one leading '/' (the run starts the text or follows a byte outside it, so a leading '/' joins a
    computed or unknown part: f"{x}/canary/sorter.py"), then a leading "./"; "" when nothing known precedes
    (spelledDirectory)."""
    start = at
    while start > 0 and re.match(r"[A-Za-z0-9_.\-/]", text[start - 1]):
        start -= 1
    return text[start:at].removesuffix("/").removeprefix("/").removeprefix("./")


def _same_trailing_segments(spelled: str, directory: str) -> bool:
    """Whether one directory is the other or ends in it as whole segments, the spelled one read by _known_directory;
    an empty directory, or one a ".." leaves unknown, agrees with every directory (sameTrailingSegments)."""
    known = _known_directory(spelled)
    if known is None or known == "" or directory == "." or known == directory:
        return True
    return known.endswith("/" + directory) or directory.endswith("/" + known)


def _known_directory(spelled: str) -> str | None:
    """A spelled directory with its empty and "." segments dropped and each ".." taking back the segment before it;
    None when a ".." climbs above what the string spells, so the directory is relative to a place the proof cannot
    know: os.ReadFile("../data/sample.go") (knownDirectory)."""
    kept: list[str] = []
    for segment in spelled.split("/"):
        if segment in ("", "."):
            continue
        if segment == "..":
            if not kept:
                return None
            kept.pop()
        else:
            kept.append(segment)
    return "/".join(kept)


def needle_applies(needle: Needle, path: str, segment: Segment, at: int, end: int = -1) -> bool:
    """needleApplies: a qualified or distinctive needle everywhere; a moved file's needle of any kind (base name,
    pattern, fragment) only inside a bare span; any other string needle only inside a bare span of a fixed-set file
    (a gate/nets.json value: of a fixed-set net). The occurrence runs from at to end (at plus the needle's length
    when end is negative)."""
    if end < 0:
        end = at + len(needle.text)
    if needle.moved_from:
        return any(start <= at and end <= stop for start, stop in segment.bare)
    if needle.kind != STRING:
        return True
    where = f"{rename_map.NETS_FILE}#{segment.net}" if segment.net else path
    if where not in needle.fixed:
        return False
    return any(start <= at and end <= stop for start, stop in segment.bare)


class KeptOccurrences:
    """The kept entries of one after-side file (scankept.go): a gate/nets.json entry names the index-th whole-word
    occurrence of a needle in its net's field at the before side, carried to the after side by word position; a
    source entry's before line is carried by kept_line_map and its token by its place among the line's string
    tokens."""

    def __init__(
        self, path: str, before: str, after: str, rmap: rename_map.RenameMap, before_nets: dict[tuple[str, str], str]
    ) -> None:
        self.path, self.rmap, self.before_nets, self.before = path, rmap, before_nets, before
        self.ranges: list[tuple[int, int, int]] = []  # (start, end, entry) of each source entry's after-side token
        line_map: dict[int, int] | None = None
        for i, kept in enumerate(rmap.kept):
            if kept.file != path or path == rename_map.NETS_FILE:
                continue
            if line_map is None:
                line_map = rename_pairing.kept_line_map(before, after)
            after_line = line_map.get(kept.line)
            if after_line is None:
                continue
            span = _kept_token(
                _string_tokens_on_line(path, before, kept.line), _string_tokens_on_line(path, after, after_line), kept
            )
            if span is not None:
                self.ranges.append((*span, i))

    def entry_at(self, segment: Segment, needle: Needle, at: int) -> int:
        """The index of the kept entry naming the occurrence at `at` of the needle in the segment; -1 when none."""
        entry = self._net_entry(segment, needle, at)
        if entry >= 0:
            return entry
        offset = segment.offset + at
        return next((i for start, end, i in self.ranges if start <= offset < end), -1)

    def _net_entry(self, segment: Segment, needle: Needle, at: int) -> int:
        """keptNetOccurrence: when the before and after values hold different numbers of words no entry names it."""
        if not segment.net or not any(k.net == segment.net for k in self.rmap.kept):
            return -1
        before_value = self.before_nets.get((segment.net, segment.field), "")
        occurrences = word_occurrences(before_value, needle.text)
        if len(WORD_RUN.findall(before_value)) != len(WORD_RUN.findall(segment.text)):
            return -1
        words_before = len(WORD_RUN.findall(segment.text[:at]))
        for i, kept in enumerate(self.rmap.kept):
            if (
                kept.file == rename_map.NETS_FILE
                and kept.net == segment.net
                and kept.field == segment.field
                and kept.index < len(occurrences)
                and len(WORD_RUN.findall(before_value[: occurrences[kept.index]])) == words_before
            ):
                return i
        return -1


def _kept_token(
    before_tokens: list[tuple[int, str]], after_tokens: list[tuple[int, str]], kept: rename_map.KeptString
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
    return [(start + s, lines[line - 1][s:e]) for s, e in _text_line_parts(lines[line - 1])[1]]


def _text_line_parts(line: str) -> tuple[int, list[tuple[int, int]]]:
    """textLineParts: the length of the line's code before a '#' outside quotes, and each '"' or "'" quoted span of
    that code, a backslash escaping the character after it; a quote left open runs to the line's end."""
    spans: list[tuple[int, int]] = []
    i = 0
    while i < len(line):
        if line[i] == "#":
            return i, spans
        if line[i] in "\"'":
            end = i + 1
            while end < len(line) and line[end] != line[i]:
                end += 2 if line[end] == "\\" else 1
            end = min(end + 1, len(line))
            spans.append((i, end))
            i = end
            continue
        i += 1
    return len(line), spans


def word_occurrences(text: str, needle: str) -> list[int]:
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
