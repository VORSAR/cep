"""Rule N of design note §2.9 (gate/nets.json held to a rename) for the Python proof (§3.8): the port of
tools/astequal/netsrule.go's compareRuleN with the same verdicts and messages (without the "renamecheck: " prefix),
and tie 2's mutant comparer on renamecheck's own core for a net whose mutation names Python files (DQ-10)."""

import ast
import dataclasses
import json
import re
from collections.abc import Callable, Mapping

from gate.bench import rename_lawfiles, rename_strings, renamecheck

NETS_FILE = renamecheck.NETS_FILE

# The fields that say what a net plants, and with guards the fields that take the path forms and then their edits.
MUTATION_FIELDS = ("find", "replace", "patch", "file", "pkg")
EDITABLE_FIELDS = (*MUTATION_FIELDS, "guards")

# A hunk header as gate/bench/mutate.py reads it, at the start of any line.
HUNK_HEADER = re.compile(r"^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@", re.MULTILINE)

PATH_FORMS_MISSING = "net {net}: the path forms are not built yet"
GO_NET_REFUSAL = "net {net}: a Go net under a Python map; the Go proof judges it"
MUTANT_REFUSAL = (
    "net {net}: the mutant does not parse at {side}; prove it by nets-anchors and list it for the reviewers"
)

# Tie 2 (DQ-10): the rename compare of a net's before and after mutants (the files its mutation names, mutated, by
# path at each side) → (the difference, or ""; the exit-2 refusal, or "").
type MutantComparer = Callable[[str, dict[str, str], dict[str, str]], tuple[str, str]]


@dataclasses.dataclass(frozen=True)
class NetsSources:
    """What rule N reads beside gate/nets.json: the text of every file a net's mutation names, at each side by that
    side's path; per changed source file (by its before path) its 1-based before lines → after lines, a file absent
    keeping its lines; and the path forms P on one whole value (None: not built, which refuses a map with a files or
    packages entry)."""

    before: Mapping[str, str]
    after: Mapping[str, str]
    line_maps: Mapping[str, Mapping[int, int]] = dataclasses.field(default_factory=dict)
    path_forms: Callable[[str], str] | None = None

    def after_line(self, path: str, line: int) -> int | None:
        """The after-side line the source diff gives for line of the before file path; None when it has none."""
        lines = self.line_maps.get(path)
        if lines is None:
            return line
        return lines.get(line)


def lawfiles_path_forms(
    rmap: renamecheck.RenameMap, module: str, tracked_before: frozenset[str]
) -> Callable[[str], str]:
    """The path forms of gate.bench.rename_lawfiles on one whole gate/nets.json value."""
    return lambda value: rename_lawfiles.apply_path_forms(NETS_FILE, value, rmap, module, tracked_before)


# The JSON side: gate/nets.json decoded with its key order and number texts (renamecheck's decoder), printed compact.


def _decode(data: bytes) -> tuple[object, str]:
    """One side of gate/nets.json; a duplicate key at any depth is refused."""
    try:
        text = data.decode("utf-8")
    except UnicodeDecodeError:
        return None, f"{NETS_FILE}: not JSON: invalid UTF-8"
    try:
        value, end = renamecheck.decode_json_value(text, 0)
        end = renamecheck.skip_json_whitespace(text, end)
        if end < len(text):
            raise renamecheck.NotJSON("more than one top-level value")
    except renamecheck.DuplicateJSONKey as err:
        return None, f"{NETS_FILE}: duplicate key {renamecheck.go_quote(str(err.args[0]))}"
    except renamecheck.NotJSON as err:
        return None, f"{NETS_FILE}: not JSON: {err}"
    return value, ""


def law_json(value: object) -> str:
    """value as compact JSON: object keys in source order, numbers as written."""
    match value:
        case None:
            return "null"
        case bool():
            return "true" if value else "false"
        case renamecheck.JSONNumber():
            return value.text
        case str():
            return json.dumps(value, ensure_ascii=False)
        case list():
            return "[" + ",".join(law_json(element) for element in value) + "]"
        case renamecheck.JSONObject():
            return "{" + ",".join(f"{law_json(key)}:{law_json(value.vals[key])}" for key in value.keys) + "}"
    return ""


def _value_json(net: renamecheck.JSONObject, key: str) -> str:
    return law_json(net.vals[key]) if key in net.vals else "absent"


def _union_keys(a: renamecheck.JSONObject, b: renamecheck.JSONObject) -> list[str]:
    """a's keys in order, then b's keys a lacks."""
    return [*a.keys, *(key for key in b.keys if key not in a.vals)]


def _exact_value(label: str, before: renamecheck.JSONObject, after: renamecheck.JSONObject, key: str) -> list[str]:
    """One differ line when key's value differs between the sides ("absent" names a missing one)."""
    b, a = _value_json(before, key), _value_json(after, key)
    return [] if b == a else [f"{label}: {b} → {a}, want {b}"]


def locate_in_value(value: str, from_: str, line: int) -> tuple[int, int]:
    """The start of from_'s first occurrence in value (counting only those starting on the 1-based line within value
    when line > 0) and the number of such occurrences."""
    start, count, offset = 0, 0, 0
    while offset <= len(value):
        found = value.find(from_, offset)
        if found < 0:
            break
        if line == 0 or value.count("\n", 0, found) + 1 == line:
            if count == 0:
                start = found
            count += 1
        offset = found + 1
    return start, count


def _replace_at(value: str, start: int, from_: str, to: str) -> str:
    return value[:start] + to + value[start + len(from_) :]


# The patch reader: a patch's hunks as gate/bench/mutate.py reads them but without trusting the counts.


@dataclasses.dataclass
class PatchHunk:
    """One hunk: its file (the +++ path), its header line and its old and new blocks."""

    path: str
    header: str
    old: str = ""
    new: str = ""

    def add_body_line(self, line: str) -> None:
        tag, body = (" ", "\n") if line == "\n" else (line[:1], line[1:])  # an editor may strip a blank context line
        if tag != "+":
            self.old += body
        if tag != "-":
            self.new += body


def _split_after_newlines(text: str) -> list[str]:
    """Go's strings.SplitAfter(text, "\\n"): each line keeps its newline, a last (possibly empty) part kept."""
    parts = text.split("\n")
    return [part + "\n" for part in parts[:-1]] + [parts[-1]]


def _is_file_header(lines: list[str], k: int) -> bool:
    """A --- line followed by a +++ line, or that +++ line."""
    return (lines[k].startswith("--- ") and k + 1 < len(lines) and lines[k + 1].startswith("+++ ")) or (
        lines[k].startswith("+++ ") and k > 0 and lines[k - 1].startswith("--- ")
    )


def _split_file_header(line: str) -> tuple[str, str, str, str]:
    """A ---/+++ line's marker, its a/ or b/ prefix, its path and the rest."""
    marker, path, prefix, tail = line[:4], line[4:], "", ""
    if path.startswith(("a/", "b/")):
        prefix, path = path[:2], path[2:]
    ends = [k for k in (path.find("\t"), path.find("\n")) if k >= 0]
    if ends:
        path, tail = path[: min(ends)], path[min(ends) :]
    return marker, prefix, path, tail


def read_patch(patch: str) -> tuple[list[PatchHunk], str]:
    """A patch's hunks (a body runs while lines start ' ', '-' or '+' or are blank, so a rewrapped block reads whole)
    and its frame, the rest."""
    hunks: list[PatchHunk] = []
    frame, path, in_hunk = "", "", False
    lines = _split_after_newlines(patch)
    for k, line in enumerate(lines):
        if _is_file_header(lines, k):
            marker, _, header_path, _ = _split_file_header(line)
            if marker == "+++ ":
                path = header_path
            frame, in_hunk = frame + line, False
        elif HUNK_HEADER.match(line):
            hunks.append(PatchHunk(path, line.removesuffix("\n")))
            in_hunk = True
        elif in_hunk and line and line[0] in " -+\n":
            hunks[-1].add_body_line(line)
        else:
            frame += line
    return hunks, frame


def _hunk_counts(header: str) -> tuple[int, int]:
    """The old and new counts (1 when omitted) of a header read_patch matched."""
    match = HUNK_HEADER.match(header)
    assert match is not None
    return int(match[2] or "1"), int(match[4] or "1")


def _patch_token_text(patch: str) -> str:
    """What the token rule reads of a patch: its frame, then each hunk's old and new block (tags and headers out)."""
    hunks, text = read_patch(patch)
    return text + "".join(hunk.old + hunk.new for hunk in hunks)


def _occurrences(text: str, block: str, whole_lines: bool) -> list[int]:
    """Where block starts in text, overlapping ones counted; whole_lines: at a line start."""
    starts, at = [], 0
    while at <= len(text):
        found = text.find(block, at)
        if found < 0:
            break
        if not whole_lines or found == 0 or text[found - 1] == "\n":
            starts.append(found)
        at = found + 1
    return starts


def _line_of(text: str, offset: int) -> int:
    return text.count("\n", 0, offset) + 1


def _line_count(text: str) -> int:
    """text's number of lines, a last one without its newline counted."""
    return text.count("\n") + (1 if text and not text.endswith("\n") else 0)


def build_mutant(net: renamecheck.JSONObject, sources: Mapping[str, str]) -> tuple[dict[str, str], str]:
    """A net's mutation applied to its side's sources as gate/bench/mutate.py does (a find once in its file; each
    hunk's old block once as whole lines of the progressively mutated file), else why not."""
    patch = net.vals.get("patch")
    if not isinstance(patch, str):
        path, find = net.string("file"), net.string("find")
        starts = _occurrences(sources.get(path, ""), find, False)
        if len(starts) != 1:
            return {}, f"the find occurs {len(starts)} times in {path}, not exactly once"
        return {path: sources.get(path, "").replace(find, net.string("replace"), 1)}, ""
    mutant: dict[str, str] = {}
    for hunk in read_patch(patch)[0]:
        text = mutant.get(hunk.path, sources.get(hunk.path, ""))
        starts = _occurrences(text, hunk.old, True)
        if len(starts) != 1:
            return {}, f"a hunk of {hunk.path} occurs {len(starts)} times, not exactly once"
        mutant[hunk.path] = _replace_at(text, starts[0], hunk.old, hunk.new)
    return mutant, ""


# Rule N proper.


@dataclasses.dataclass
class NetPair:
    """One net at both sides and its projection: each editable string field of the before side with the path forms,
    then its edits, applied; edited holds the fields an edits entry names."""

    id: str
    before: renamecheck.JSONObject
    after: renamecheck.JSONObject
    projected: dict[str, str] = dataclasses.field(default_factory=dict)
    edited: set[str] = dataclasses.field(default_factory=set)

    def is_mutation_changed(self) -> bool:
        return any(
            key in MUTATION_FIELDS and _value_json(self.before, key) != _value_json(self.after, key)
            for key in _union_keys(self.before, self.after)
        )


def compare_rule_n(
    before: bytes, after: bytes, rmap: renamecheck.RenameMap, sources: NetsSources, mutants: MutantComparer
) -> tuple[list[str], list[str]]:
    """Rule N of design note §2.9 (gate/nets.json): the nets paired by id in order, retired equal, each net's fields
    equal to their projections, a changed mutation reanchored with its hunk headers following the source (DA-9), and
    the three ties (mutants decides tie 2). (differ, refused); any refusal (exit 2) is returned alone."""
    before_top, before_refusal = _decode(before)
    after_top, after_refusal = _decode(after)
    if refused := [message for message in (before_refusal, after_refusal) if message]:
        return [], refused
    forms = sources.path_forms
    if not rmap.files and not rmap.packages:
        forms = _no_path_forms  # the path forms substitute only per files or packages entry
    rule = _NetsRule(rmap, sources, forms)
    differ = rule.pair_nets(before_top, after_top)
    if forms is None:
        return [], [PATH_FORMS_MISSING.format(net=pair.id) for pair in rule.pairs]
    refused = [rule.apply_edit(i, edit) for i, edit in enumerate(rmap.edits) if edit.file == NETS_FILE]
    if refused := [message for message in refused if message]:
        return [], refused
    for pair in rule.pairs:
        pair_differ, refusal = rule.compare_pair(pair, mutants)
        differ += pair_differ
        refused += [refusal] if refusal else []
    if refused:
        return [], refused
    return differ, []


def _no_path_forms(value: str) -> str:
    return value


class _NetsRule:
    """gate/nets.json under one map."""

    def __init__(self, rmap: renamecheck.RenameMap, sources: NetsSources, forms: Callable[[str], str] | None) -> None:
        self.rmap = rmap
        self.sources = sources
        self.forms = forms
        self.pairs: list[NetPair] = []

    def pair_nets(self, before_top: object, after_top: object) -> list[str]:
        """The top level's other keys compared exactly; the nets paired index by index while ids agree."""
        if not isinstance(before_top, renamecheck.JSONObject) or not isinstance(after_top, renamecheck.JSONObject):
            return [f"{NETS_FILE}: the top level is not an object"]
        differ: list[str] = []
        for key in _union_keys(before_top, after_top):
            if key != "nets":
                differ += _exact_value(key, before_top, after_top, key)
        before_nets, after_nets = before_top.list("nets"), after_top.list("nets")
        for k in range(max(len(before_nets), len(after_nets))):
            if not self._pair_net(before_nets, after_nets, k):
                return [*differ, f"nets: ids differ at {k}"]
        return differ

    def _pair_net(self, before_nets: list, after_nets: list, k: int) -> bool:
        if k >= len(before_nets) or k >= len(after_nets):
            return False
        before_net, after_net = before_nets[k], after_nets[k]
        if not isinstance(before_net, renamecheck.JSONObject) or not isinstance(after_net, renamecheck.JSONObject):
            return False
        if not before_net.has("id") or before_net.string("id") != after_net.string("id"):
            return False
        pair = NetPair(before_net.string("id"), before_net, after_net)
        if self.forms is not None:
            for key in before_net.keys:
                value = before_net.vals[key]
                if isinstance(value, str) and key in EDITABLE_FIELDS:
                    pair.projected[key] = self.field_path_forms(key, value)
        self.pairs.append(pair)
        return True

    def field_path_forms(self, field: str, value: str) -> str:
        """The path forms on a field: a patch's ---/+++ paths, any other field's whole value; a pkg takes the bare
        form of a packages move first (the nets schema's repo-relative directory)."""
        assert self.forms is not None
        if field == "pkg":
            for move in self.rmap.packages:
                if value == move.from_ or value.startswith(move.from_ + "/"):
                    return move.to + value[len(move.from_) :]
        if field != "patch":
            return self.forms(value)
        lines = _split_after_newlines(value)
        for k, line in enumerate(lines):
            if _is_file_header(lines, k):
                marker, prefix, path, tail = _split_file_header(line)
                lines[k] = marker + prefix + self.field_path_forms("file", path) + tail
        return "".join(lines)

    def apply_edit(self, i: int, edit: renamecheck.LawEdit) -> str:
        """edits[i] applied to its net's projection; a patch takes the token rule on its frame and blocks (DA-9)."""
        not_found = f'edits[{i}]: "{edit.from_}" not found in net {edit.net} {edit.field}'
        pair = next((pair for pair in self.pairs if pair.id == edit.net), None)
        if pair is None:
            return not_found
        original = pair.before.vals.get(edit.field)
        if not isinstance(original, str):
            return not_found
        start, count = locate_in_value(original, edit.from_, edit.line)
        if count == 0:
            return not_found
        if pair.after.vals.get(edit.field) == original:
            return f"edits[{i}]: listed but {edit.net}.{edit.field} is unchanged"
        if count > 1:
            return f'edits[{i}]: "{edit.from_}" occurs {count} times in net {edit.net} {edit.field}; give its line'
        if self.field_path_forms(edit.field, original) == _replace_at(original, start, edit.from_, edit.to):
            return f"edits[{i}]: the path forms already make this change"
        current = pair.projected[edit.field]
        start, count = locate_in_value(current, edit.from_, edit.line)
        if count != 1:
            return not_found
        edited = _replace_at(current, start, edit.from_, edit.to)
        ruled, edited_ruled = current, edited
        if edit.field == "patch":
            ruled, edited_ruled = _patch_token_text(current), _patch_token_text(edited)
        reason, ok = rename_strings.token_rule(ruled, edited_ruled, rename_lawfiles.rename_pairs(self.rmap))
        if not ok:
            return f'edits[{i}]: "{edit.from_}" → "{edit.to}" is not a rename under this map ({reason})'
        pair.projected[edit.field] = edited
        pair.edited.add(edit.field)
        return ""

    def compare_pair(self, pair: NetPair, mutants: MutantComparer) -> tuple[list[str], str]:
        """One net's fields, then for a changed mutation its reanchored mark and the ties."""
        prefix = f"net {pair.id}: "
        differ: list[str] = []
        for key in _union_keys(pair.before, pair.after):
            if key == "reanchored":
                continue
            if key in EDITABLE_FIELDS:
                differ += _compare_field(pair, key)
            else:
                differ += _exact_value(prefix + key, pair.before, pair.after, key)
        if differ:
            return differ, ""
        before, after = _value_json(pair.before, "reanchored"), _value_json(pair.after, "reanchored")
        if before != after and (before != "absent" or after != "true"):
            return [f"{prefix}reanchored: {before} → {after}, want {before}"], ""
        if not pair.is_mutation_changed():
            return [], ""
        if after != "true":
            return [prefix + "a mutation field changed and reanchored is not set"], ""
        return self._compare_ties(pair, mutants)

    def _compare_ties(self, pair: NetPair, mutants: MutantComparer) -> tuple[list[str], str]:
        """DA-9's hunk rule and the ties 1 and 2 for one net whose mutation changed."""
        prefix = f"net {pair.id}: "
        differ = self._hunk_header_differences(pair)
        before_mutant, before_why = build_mutant(pair.before, self.sources.before)
        after_mutant, after_why = build_mutant(pair.after, self.sources.after)
        whys = self._anchor_differences(pair) or [why for why in (before_why, after_why) if why]
        differ += [f"{prefix}the anchor is not the renamed source ({why})" for why in whys]
        if differ:
            return differ, ""
        difference, refusal = mutants(pair.id, before_mutant, after_mutant)
        if refusal:
            return [], refusal
        if difference:
            return [f"{prefix}the after mutant is not the before mutant renamed ({difference})"], ""
        return [], ""

    def _hunk_header_differences(self, pair: NetPair) -> list[str]:
        """DA-9's hunk rule: a header's counts change exactly as the source changes the old block's."""
        before_hunks, _ = read_patch(pair.before.string("patch"))
        after_hunks, _ = read_patch(pair.after.string("patch"))
        differ = []
        for k, (b, a) in enumerate(zip(before_hunks, after_hunks, strict=False)):
            same_counts = _line_count(b.old) == _line_count(a.old) and _line_count(b.new) == _line_count(a.new)
            if (b.header != a.header or not same_counts) and not self._is_header_following_source(b, a):
                differ.append(f"net {pair.id}: hunk {k + 1} header {b.header} → {a.header} does not follow the source")
        return differ

    def _is_header_following_source(self, before: PatchHunk, after: PatchHunk) -> bool:
        before_old, before_new = _hunk_counts(before.header)
        after_old, after_new = _hunk_counts(after.header)
        if after_old != _line_count(after.old) or after_new != _line_count(after.new):
            return False
        delta = self._source_delta(before)
        return delta is not None and after_old - before_old == delta and after_new - before_new == delta

    def _source_delta(self, hunk: PatchHunk) -> int | None:
        """How many lines the source diff adds to the before hunk's old block; None when it cannot say."""
        text = self.sources.before.get(hunk.path, "")
        starts = _occurrences(text, hunk.old, True)
        if len(starts) != 1:
            return None
        first, count = _line_of(text, starts[0]), _line_count(hunk.old)
        after_first = self.sources.after_line(hunk.path, first)
        after_end: int | None = _line_count(self.sources.after.get(self.field_path_forms("file", hunk.path), "")) + 1
        if first + count <= _line_count(text):
            after_end = self.sources.after_line(hunk.path, first + count)
        if after_first is None or after_end is None:
            return None
        return after_end - after_first - count

    def _anchor_differences(self, pair: NetPair) -> list[str]:
        """Tie 1: a changed find or hunk old block occurs once at each side, where the source maps it."""
        whys = []
        before_find = pair.before.vals.get("find")
        if isinstance(before_find, str) and before_find != pair.after.string("find"):
            whys.append(
                self._anchor_difference(
                    "find",
                    pair.before.string("file"),
                    pair.after.string("file"),
                    before_find,
                    pair.after.string("find"),
                )
            )
        before_hunks, _ = read_patch(pair.before.string("patch"))
        after_hunks, _ = read_patch(pair.after.string("patch"))
        for k, (b, a) in enumerate(zip(before_hunks, after_hunks, strict=False)):
            if b.old != a.old:
                whys.append(self._anchor_difference(f"hunk {k + 1}", b.path, a.path, b.old, a.old))
        return [why for why in whys if why]

    def _anchor_difference(
        self, kind: str, before_path: str, after_path: str, before_text: str, after_text: str
    ) -> str:
        """ "" when the anchor ties to the source, else why not; a hunk's block takes whole lines."""
        whole_lines = kind != "find"
        before_source, after_source = self.sources.before.get(before_path, ""), self.sources.after.get(after_path, "")
        before_starts = _occurrences(before_source, before_text, whole_lines)
        if len(before_starts) != 1:
            return f"the before {kind} occurs {len(before_starts)} times in {before_path}"
        after_starts = _occurrences(after_source, after_text, whole_lines)
        if len(after_starts) != 1:
            return f"the after {kind} occurs {len(after_starts)} times in {after_path}"
        before_line, after_line = _line_of(before_source, before_starts[0]), _line_of(after_source, after_starts[0])
        want = self.sources.after_line(before_path, before_line)
        if want is None:
            return f"line {before_line} of {before_path} has no after line"
        if after_line != want:
            return (
                f"the after {kind} starts on line {after_line} of {after_path}; "
                f"the source maps line {before_line} to {want}"
            )
        return ""


def _compare_field(pair: NetPair, key: str) -> list[str]:
    """An editable field against its projection, a patch's hunk header numbers aside."""
    projected = pair.projected.get(key)
    if projected is None:
        return _exact_value(f"net {pair.id}: {key}", pair.before, pair.after, key)
    after = pair.after.vals.get(key)
    if isinstance(after, str) and (
        after == projected
        or (key == "patch" and HUNK_HEADER.sub("@@ @@", after) == HUNK_HEADER.sub("@@ @@", projected))
    ):
        return []
    if key not in pair.edited and pair.after.vals.get(key) != pair.before.vals.get(key):
        return [f"net {pair.id}: {key} changed and no edits entry lists it"]
    return [
        f"net {pair.id}: {key}: {_value_json(pair.before, key)} → {_value_json(pair.after, key)}, "
        f"want {law_json(projected)}"
    ]


def python_mutants(
    rmap: renamecheck.RenameMap, before_files: Mapping[str, str], after_files: Mapping[str, str]
) -> MutantComparer:
    """Tie 2 for a Python map (§3.8, DQ-10): each side's mutant laid over that side's Python files, then renamecheck's
    compare on the two with the same map (the leftover scan left to the commit's own compare: the mutant sides hold
    Python files only); a Go net is the Go proof's, a mutant that does not parse is refused."""

    def compare_mutants(net_id: str, before_mutant: dict[str, str], after_mutant: dict[str, str]) -> tuple[str, str]:
        if any(path.endswith(".go") for path in (*before_mutant, *after_mutant)):
            return "", GO_NET_REFUSAL.format(net=net_id)
        for side, mutant in (("before", before_mutant), ("after", after_mutant)):
            for path in sorted(mutant):
                try:
                    ast.parse(mutant[path], filename=path)
                except SyntaxError, ValueError:
                    return "", MUTANT_REFUSAL.format(net=net_id, side=side)
        before = {**before_files, **before_mutant}
        after = {**after_files, **after_mutant}
        changed = frozenset(path for path in before.keys() | after.keys() if before.get(path) != after.get(path))
        verdict = renamecheck.compare(before, after, rmap, changed, leftover_scan=False)
        if verdict.refused:
            return "", MUTANT_REFUSAL.format(net=net_id, side="before and after")
        return "; ".join(verdict.differ), ""

    return compare_mutants


# The wiring (netswire.go's judgeNets): rule N on one commit's sides as the adapter loaded them.

NOT_LOADED_REFUSAL = "{path} changed but its bytes were not loaded at the {side} side"


def judge_nets(
    before_nets: bytes,
    after_nets: bytes,
    before: Mapping[str, str],
    after: Mapping[str, str],
    rmap: renamecheck.RenameMap,
    module: str,
) -> tuple[list[str], list[str]]:
    """Rule N wired to one commit's sides (path → text): the sources of every net whose mutation changed, the line
    maps of their changed files and the rename compare of each such net's mutants over each side's Python files
    (tie 2). A needed source a side does not hold is refused before rule N runs. (differ, refused)."""
    forms = lawfiles_path_forms(rmap, module, frozenset(before))
    before_paths, after_paths = changed_net_paths(before_nets, after_nets), changed_net_paths(after_nets, before_nets)
    refused = [
        NOT_LOADED_REFUSAL.format(path=path, side=side)
        for side, paths, texts in (("before", before_paths, before), ("after", after_paths, after))
        for path in paths
        if path not in texts
    ]
    if refused:
        return [], refused
    line_maps: dict[str, dict[int, int]] = {}
    for path in before_paths:
        after_source = after.get(forms(path) if rmap.files or rmap.packages else path)
        if after_source is not None and after_source != before[path]:
            line_maps[path] = source_line_map(before[path], after_source)
    sources = NetsSources(
        before={path: before[path] for path in before_paths},
        after={path: after[path] for path in after_paths},
        line_maps=line_maps,
        path_forms=forms,
    )
    python_before = {path: text for path, text in before.items() if path.endswith(".py")}
    python_after = {path: text for path, text in after.items() if path.endswith(".py")}
    return compare_rule_n(before_nets, after_nets, rmap, sources, python_mutants(rmap, python_before, python_after))


def changed_net_paths(nets: bytes, other: bytes) -> list[str]:
    """Every path the mutation of a net of nets names (its file, or each +++ path of its patch) when that net's
    mutation fields differ from the same id's in other, or other has no such net; sorted, each once. A file that does
    not decode names nothing (rule N refuses it)."""
    mutations = {net.string("id"): _net_mutation(net) for net in _decoded_nets(other)}
    paths: set[str] = set()
    for net in _decoded_nets(nets):
        if mutations.get(net.string("id")) == _net_mutation(net):
            continue
        patch = net.vals.get("patch")
        if isinstance(patch, str):
            paths.update(hunk.path for hunk in read_patch(patch)[0])
        else:
            paths.add(net.string("file"))
    return sorted(paths)


def net_plantings(nets: bytes) -> list[tuple[str, list[str], str]]:
    """Each net of a gate/nets.json in file order: its id, the files its mutation names (gate/bench/nets.py's _paths:
    its file, or each +++ path of its patch) and its py test; none when the file does not decode."""
    plantings: list[tuple[str, list[str], str]] = []
    for net in _decoded_nets(nets):
        patch = net.vals.get("patch")
        paths = [hunk.path for hunk in read_patch(patch)[0]] if isinstance(patch, str) else [net.string("file")]
        plantings.append((net.string("id"), paths, net.string("py")))
    return plantings


def _decoded_nets(nets: bytes) -> list[renamecheck.JSONObject]:
    """The nets array's objects of a gate/nets.json; none when it does not decode."""
    top, refusal = _decode(nets)
    if refusal or not isinstance(top, renamecheck.JSONObject):
        return []
    return [net for net in top.list("nets") if isinstance(net, renamecheck.JSONObject)]


def _net_mutation(net: renamecheck.JSONObject) -> str:
    """A net's mutation fields as one text, each field's JSON in a fixed order."""
    return "\0".join(_value_json(net, field) for field in ("file", "find", "replace", "patch", "pkg"))


def source_line_map(before: str, after: str) -> dict[int, int]:
    """The line diff of a changed source file (§2.9 rule N, tie 1; netswire.go's sourceLineMap): each 1-based before
    line a longest common subsequence of whole lines keeps maps to its after line; a changed block between kept lines
    maps line by line when both sides of it have the same number of lines (a rename in place), else only its first
    line to the after block's first line (a rewrap). The line after the last maps too."""
    b, a = _split_after_newlines(before), _split_after_newlines(after)
    common = [[0] * (len(a) + 1) for _ in range(len(b) + 1)]
    for i in range(len(b) - 1, -1, -1):
        for j in range(len(a) - 1, -1, -1):
            common[i][j] = common[i + 1][j + 1] + 1 if b[i] == a[j] else max(common[i + 1][j], common[i][j + 1])
    lines: dict[int, int] = {}
    i = j = block_before = block_after = 0
    while i < len(b) and j < len(a):
        if b[i] == a[j]:
            _map_changed_block(lines, block_before, i, block_after, j)
            lines[i + 1] = j + 1
            i, j = i + 1, j + 1
            block_before, block_after = i, j
        elif common[i + 1][j] >= common[i][j + 1]:
            i += 1
        else:
            j += 1
    return lines


def _map_changed_block(lines: dict[int, int], from_before: int, to_before: int, from_after: int, to_after: int) -> None:
    """The before lines [from_before, to_before) of a changed block onto the after lines [from_after, to_after)
    (0-based): line by line when the lengths agree, else the first line only."""
    if from_before == to_before or from_after == to_after:
        return
    if to_before - from_before == to_after - from_after:
        for k in range(to_before - from_before):
            lines[from_before + k + 1] = from_after + k + 1
        return
    lines[from_before + 1] = from_after + 1
