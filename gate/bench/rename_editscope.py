"""The Python rename proof's edit scope (the Go proof's editscope.go): a literals or edits entry may rename a run only
where the leftover scan would flag the unedited old spelling, so the edits and the scan judge the same set of places.
Each renamed run old → new (a run position whose before and after runs differ) must be covered by a needle of an object
renamed old → new: a qualified needle occurring in the entry's from over the run, a distinctive bare needle, or a bare
needle the scan applies at the run's place in the before file (rename_scan.needle_applies with the object's fixed set;
in a .py file, rename_strings.spelled_offsets with the object's spelling scope). A moved file's needles cover any run
inside them (its pattern and fragment needles in a .py file inside a string part the string scan searches,
_string_part_segments). scan_refusals, the leftover scan's refusals with the edit scope's after them, sits here, above
rename_scan."""

from collections.abc import Callable

from gate.bench import rename_glob, rename_map, rename_scan, rename_scopes, rename_strings

# An old spelling the string scan reports in a .py file: its path, its offset there, the old and the new spelling.
type SpelledPlace = tuple[str, int, str, str]

# The moved file's needles a .py string is covered by as a non-.py segment is (_string_part_segments).
GLOB_KINDS = (rename_scan.PATTERN, rename_scan.FRAGMENT)
OUTSIDE = "is outside the leftover scan of {old} (not qualified, not distinctive, {file} not in its fixed set)"


def scan_refusals(
    before_index: dict[str, rename_scopes.PyModule],
    before_texts: dict[str, str],
    after_texts: dict[str, str],
    rmap: rename_map.RenameMap,
    resolved: list[tuple[int, rename_scopes.Binding]],
) -> tuple[list[str], list[str]]:
    """The leftover refusals in every non-.py tracked text file of after_texts (path → text), in path and line order:
    `leftover <path>:<line>: "<old>" (<qualified|string|distinctive>)`, then each kept entry of a non-.py file that
    names no occurrence of an old spelling (scankept.go's unmatchedKeptRefusals; a .py file's are rename_strings'),
    then each literals or edits entry renaming a run the scan would not flag (rename_editscope.py).
    The second list holds the lines printed but not refused: `distinctive: <spelling>` or `scoped: <spelling> (<n>
    other uses)` per resolved entry, then `checked <path>:<line>: <old>` per hit in a checked document, then each edit
    of a literals-only map, which the edit scope does not judge (rename_strings.label_lines). A kept entry's
    occurrence is not a hit: before_texts (path → text at the before side) carry each entry to the after side."""
    needles, report = rename_scan.needles(before_index, before_texts, after_texts, rmap, resolved)
    before_nets = rename_scan.nets_values(before_texts.get(rename_map.NETS_FILE, ""))
    used: set[int] = set()
    refused: list[str] = []
    checked: list[str] = []
    for path in sorted(after_texts):
        text = after_texts[path]
        if path.endswith(".py") or "\0" in text:
            continue
        kept = rename_scan.KeptOccurrences(path, before_texts.get(path, ""), text, rmap, before_nets)
        for segment in rename_scan.file_segments(path, text):
            for line, needle, token in rename_scan.hits(path, segment, needles, kept, used):
                if path in rmap.checked:
                    message, into = f"checked {path}:{line}: {token}", checked
                else:
                    message, into = f'leftover {path}:{line}: "{token}" ({needle.kind})', refused
                if message not in into:
                    into.append(message)
    refused += rename_scan.unmatched_kept_refusals(rmap, used)
    if rename_strings.is_literals_only(rmap):  # its edits rename nothing the scan looks for: the reviewers read each
        return refused, report + checked + rename_strings.label_lines(before_texts, rmap)
    return refused + edit_scope_refusals(before_index, before_texts, rmap, resolved, needles), report + checked


def edit_scope_refusals(
    before_index: dict[str, rename_scopes.PyModule],
    before_texts: dict[str, str],
    rmap: rename_map.RenameMap,
    resolved: list[tuple[int, rename_scopes.Binding]],
    needles: list[rename_scan.Needle],
) -> list[str]:
    """One refusal per literals or edits entry holding a renamed run no needle covers, naming the entry's first such
    run, in map order (literals, then edits)."""
    spelled = _spelled_places(before_index, before_texts, rmap, resolved)
    refused: list[str] = []
    for i, literal in enumerate(rmap.literals):
        refused.extend(_literal_refusal(i, literal, before_texts, rmap, needles, spelled))
    for i, edit in enumerate(rmap.edits):
        refused.extend(_edit_refusal(i, edit, needles))
    return refused


def _spelled_places(
    before_index: dict[str, rename_scopes.PyModule],
    before_texts: dict[str, str],
    rmap: rename_map.RenameMap,
    resolved: list[tuple[int, rename_scopes.Binding]],
) -> set[SpelledPlace]:
    """Every old spelling the string scan would report at the before side in the .py files the literals name."""
    files = {
        rename_strings.before_path(rmap, literal.file) for literal in rmap.literals if literal.file.endswith(".py")
    }
    modules = {name: module.path for name, module in before_index.items() if module.path in files}
    if not modules:
        return set()
    parts = {name: rename_strings.string_parts(before_texts.get(path, "")) for name, path in modules.items()}
    scopes = rename_strings.spelling_scopes(before_index, before_texts, before_index, rmap, resolved)
    return {
        (path, offset, scope.old, scope.to)
        for scope in scopes
        for name, path in modules.items()
        for part in parts[name]
        for offset in rename_strings.spelled_offsets(scope, name, part)
    }


def _literal_refusal(
    i: int,
    literal: rename_map.LiteralEdit,
    before_texts: dict[str, str],
    rmap: rename_map.RenameMap,
    needles: list[rename_scan.Needle],
    spelled: set[SpelledPlace],
) -> list[str]:
    """The literal's refusal when a renamed run lies outside the scan; none when it is not located (rule T, or
    rename_strings for a .py file, refuses it)."""
    path = rename_strings.before_path(rmap, literal.file)
    text = before_texts.get(path, "")
    start, problem = rename_strings.locate_literal(i, literal, text)
    if problem:
        return []
    python = path.endswith(".py")
    segments = _string_part_segments(text) if python else rename_scan.file_segments(path, text)
    for at, old, new in _renamed_runs(literal.from_, literal.to):
        place = start + at
        segment = _segment_holding(segments, place, old)

        def applies(
            needle: rename_scan.Needle,
            place: int = place,
            segment: rename_scan.Segment | None = segment,
            old: str = old,
            new: str = new,
        ) -> bool:
            if python and needle.kind not in GLOB_KINDS:
                return not needle.moved_from and (path, place, needle.text, needle.to) in spelled
            if segment is None:
                return False
            if needle.moved_from:
                return _base_name_covers(needle, path, segment, place - segment.offset, old, new)
            return rename_scan.needle_applies(needle, path, segment, place - segment.offset)

        if not _covered(literal.from_, at, old, new, needles, applies):
            line = text.count("\n", 0, place) + 1
            outside = OUTSIDE.format(old=old, file=literal.file)
            return [f'literals[{i}]: {literal.file}:{line}: "{old}" → "{new}" {outside}']
    return []


def _string_part_segments(text: str) -> list[rename_scan.Segment]:
    """Each string part of a .py file's text that rename_strings' scan searches for a moved file's pattern and
    fragment needles (every part but a docstring), as a segment searched whole."""
    return [
        rename_scan.Segment(part.text, part.line, part.span.start, bare=((0, len(part.text)),))
        for part in rename_strings.string_parts(text)
        if not part.docstring
    ]


def _edit_refusal(i: int, edit: rename_map.LawEdit, needles: list[rename_scan.Needle]) -> list[str]:
    """The edit's refusal when a renamed run lies outside the scan. An edit names a JSON string value, which the scan
    searches whole (bare): a gate/nets.json value as its net's, any other law file's value as the file's."""
    net = edit.net if edit.file == rename_map.NETS_FILE else ""
    value = rename_scan.Segment(edit.from_, 1, net=net, bare=((0, len(edit.from_)),))
    for at, old, new in _renamed_runs(edit.from_, edit.to):

        def applies(needle: rename_scan.Needle, at: int = at, old: str = old, new: str = new) -> bool:
            if needle.moved_from:
                return _base_name_covers(needle, edit.file, value, at, old, new)
            return rename_scan.needle_applies(needle, edit.file, value, at)

        if not _covered(edit.from_, at, old, new, needles, applies):
            where = edit.pointer if edit.has_pointer else f"{edit.net} {edit.field}"
            return [f'edits[{i}]: {edit.file} {where}: "{old}" → "{new}" {OUTSIDE.format(old=old, file=edit.file)}']
    return []


def _renamed_runs(before: str, after: str) -> list[tuple[int, str, str]]:
    """The token rule's renamed runs of an entry: (offset in before, old run, new run) at each run position whose
    runs differ, between a whole quoted token's quotes; none when the run counts differ (the token rule refuses)."""
    inner_before, inner_after = rename_strings.between_quotes(before), rename_strings.between_quotes(after)
    base = 1 if inner_before != before else 0
    old_runs = list(rename_strings.IDENTIFIER_RUN.finditer(inner_before))
    new_runs = list(rename_strings.IDENTIFIER_RUN.finditer(inner_after))
    if len(old_runs) != len(new_runs):
        return []
    return [
        (base + old.start(), old.group(), new.group())
        for old, new in zip(old_runs, new_runs, strict=True)
        if old.group() != new.group()
    ]


def _segment_holding(segments: list[rename_scan.Segment], place: int, old: str) -> rename_scan.Segment | None:
    """The scan's segment of the before file whose text holds the run at file offset place."""
    for segment in segments:
        at = place - segment.offset
        if at >= 0 and segment.text[at : at + len(old)] == old:
            return segment
    return None


def _covered(
    from_: str,
    at: int,
    old: str,
    new: str,
    needles: list[rename_scan.Needle],
    applies: Callable[[rename_scan.Needle], bool],
) -> bool:
    """Whether a needle covers the run old → new at offset at of the entry's from: a qualified needle of an object
    renamed old → new whose occurrence in from ends with the run, a moved file's needle whose occurrence holds the
    run, the object's distinctive bare needle, or its bare needle applying at the run's place."""
    end = at + len(old)
    for needle in needles:
        if needle.kind == rename_scan.QUALIFIED and needle.to in ("", new):
            for found in rename_scan.word_occurrences(from_, needle.text):
                if needle.to and found + len(needle.text) == end and needle.text.endswith("." + old):
                    return True
                if not needle.to and found <= at and end <= found + len(needle.text):
                    return True
        elif needle.moved_from:
            if applies(needle):
                return True
        elif needle.text == old and needle.to == new and (needle.kind == rename_scan.DISTINCTIVE or applies(needle)):
            return True
    return False


def _base_name_covers(
    needle: rename_scan.Needle, path: str, segment: rename_scan.Segment, at: int, old: str, new: str
) -> bool:
    """Whether the run old → new at offset at of segment lies inside an occurrence of the moved file's needle that the
    scan reports there (rename_scan.needle_spans, in a span the needle applies to), and renaming the run turns that
    token into the move's new form (_form_covered; the Go proof's moveCovers)."""
    for start, end in rename_scan.needle_spans(segment.text, needle):
        token = segment.text[start:end]
        inside = at - start
        renamed = token[:inside] + new + token[inside + len(old) :]
        holds = 0 <= inside <= len(token) - len(old) and _form_covered(needle, token, renamed)
        if holds and rename_scan.needle_applies(needle, path, segment, start, end):
            return True
    return False


def _form_covered(needle: rename_scan.Needle, old_token: str, new_token: str) -> bool:
    """Whether new_token is the move's new form of old_token (formCovered): for a pattern one holding a glob
    character whose matches of the two base names are the old token's swapped, for a fragment a word-boundary
    fragment of the new base name the old one does not share, for the base name the new base name itself."""
    old_base, new_base = needle.moved_from.rpartition("/")[2], needle.to
    if needle.kind == rename_scan.PATTERN:
        return (
            any(c in "*?[" for c in new_token)
            and rename_glob.token_matches_name(new_token, new_base)
            == rename_glob.token_matches_name(old_token, old_base)
            and rename_glob.token_matches_name(new_token, old_base)
            == rename_glob.token_matches_name(old_token, new_base)
        )
    if needle.kind == rename_scan.FRAGMENT:
        return new_token in rename_scan.fragment_texts(new_base, old_base)
    return new_token == new_base
