"""The Python rename proof's law files (rule J): gate/law.json, gate/registry.json and tools/importcheck/rules.json
held to a rename map, and the path forms P that rename other files' path-shaped string values.

A port of the Go reference, tools/astequal/lawfiles.go (rule J) and others.go (the path forms, the token rule's
pairs), giving the same verdicts and the same messages for every input; the messages carry no tool prefix (the
caller adds "renamecheck: "). Both sides decode with renamecheck's Go-faithful JSON decoder: a duplicate key is
refused where Go meets it, a number keeps its source text (1.0 is not 1), and object keys keep their source order.
"""

import dataclasses
import json
import re
from collections.abc import Collection

from gate.bench import rename_map, rename_pairing

# The one file whose bare package directories and object keys take the path forms.
IMPORT_RULES_FILE = "tools/importcheck/rules.json"

# The files rule J examines.
RULE_J_FILES = ("gate/law.json", "gate/registry.json", IMPORT_RULES_FILE)

# A canonical array index in an RFC 6901 pointer, as Go's strconv.Itoa(strconv.Atoi(token)) == token accepts it.
CANONICAL_INDEX = re.compile(r"0|[1-9][0-9]{0,18}", flags=re.ASCII)


@dataclasses.dataclass(frozen=True)
class PathFormsAnchor:
    """What the path forms anchor to: the module path ("github.com/vorsar/cep") and the before side's tracked file
    paths."""

    module: str
    tracked_before: frozenset[str] = frozenset()


# The path forms P (others.go's applyPathForms).


def apply_path_forms(
    file: str, value: str, rmap: rename_map.RenameMap, module: str, tracked_before: Collection[str]
) -> str:
    """The path forms P on one whole string value of file: the first files or packages entry whose
    form the value takes is substituted; anything else, prose holding a path included, is returned unchanged."""
    for move in rmap.files:
        moved = _apply_file_forms(value, move)
        if moved is not None:
            return moved
    for move in rmap.packages:
        moved = _apply_package_forms(file, value, move, module, tracked_before)
        if moved is not None:
            return moved
    return value


def _apply_file_forms(value: str, move: rename_map.PathMove) -> str | None:
    """A files entry: the path whole or followed by '/', ':' or '#'; for a .py file also its dotted module whole or
    followed by '.'."""
    if value.startswith(move.from_):
        rest = value[len(move.from_) :]
        if rest == "" or rest[0] in "/:#":
            return move.to + rest
    if not (move.from_.endswith(".py") and move.to.endswith(".py")):
        return None
    dotted = rename_pairing.dotted_module(move.from_)
    if value.startswith(dotted):
        rest = value[len(dotted) :]
        if rest == "" or rest[0] == ".":
            return rename_pairing.dotted_module(move.to) + rest
    return None


def _apply_package_forms(
    file: str, value: str, move: rename_map.PathMove, module: str, tracked_before: Collection[str]
) -> str | None:
    """A packages entry: <module>/from and ./from, whole or followed by '/'; from/<rest> when rest is a pattern or
    names a tracked path under from/ (never the standard library's io/fs); bare from only in rules.json."""
    for prefix in (module + "/", "./"):
        head = prefix + move.from_
        if value.startswith(head):
            rest = value[len(head) :]
            if rest == "" or rest[0] == "/":
                return prefix + move.to + rest
    if value == move.from_ and file == IMPORT_RULES_FILE:
        return move.to
    head = move.from_ + "/"
    if not value.startswith(head):
        return None
    rest = value[len(head) :]
    if not (_is_package_pattern(rest) or _names_tracked_path(value, tracked_before)):
        return None
    return move.to + "/" + rest


def _is_package_pattern(rest: str) -> bool:
    """A rest made only of the patterns `*` and `...`."""
    return all(element in ("*", "...") for element in rest.split("/"))


def _names_tracked_path(path: str, tracked_before: Collection[str]) -> bool:
    """Whether path, without a trailing /... or /*, is a tracked file or a directory holding one."""
    while True:
        trimmed = path.removesuffix("/...").removesuffix("/*")
        if trimmed == path:
            break
        path = trimmed
    if path in tracked_before:
        return True
    return any(tracked.startswith(path + "/") for tracked in tracked_before)


# Rule J (lawfiles.go's compareRuleJ).


def compare_rule_j(
    path: str, before: bytes, after: bytes, rmap: rename_map.RenameMap, anchor: PathFormsAnchor
) -> tuple[list[str], list[str]]:
    """Rule J: after must equal before with the path forms applied to every string value (and to
    rules.json's object keys), then path's edits applied, each at its RFC 6901 pointer, found once in that string
    value (or on its line within it) and passing the token rule. Numbers, booleans, nulls, array order and object
    keys with their order must be equal. Returns (differ, refused): one line per differing value (exit 1), and the
    exit-2 messages (then nothing is compared)."""
    refused: list[str] = []
    before_value, refusal = _decode_law_file(path, before)
    if refusal:
        refused.append(refusal)
    after_value, refusal = _decode_law_file(path, after)
    if refusal:
        refused.append(refusal)
    if refused:
        return [], refused
    law_file = _RuleJFile(path, rmap, anchor, before_value, None, after_value)
    law_file.projected = law_file.project_path_forms(before_value)
    for i, edit in enumerate(rmap.edits):
        if edit.file != path:
            continue
        if refusal := law_file.apply_edit(i, edit):
            refused.append(refusal)
    if refused:
        return [], refused
    return law_file.compare_values("", law_file.before, law_file.projected, law_file.after), []


def min_wants_pair_refusals(before_registry: bytes, before_law: bytes, rmap: rename_map.RenameMap) -> list[str]:
    """The pairing of a map's integer edits (Go's minWantsPairRefusals): each min_wants edit of a gate/registry.json row
    moves with an equal edit of the min_wants of the gate/law.json instrument whose row is that row's id, and the
    reverse. The files are the before side's; an edit whose row cannot be read is left to rule J's own refusal."""
    row_key = {rename_map.REGISTRY_FILE: "id", rename_map.LAW_FILE: "row"}
    other = {rename_map.REGISTRY_FILE: rename_map.LAW_FILE, rename_map.LAW_FILE: rename_map.REGISTRY_FILE}
    docs = {
        rename_map.REGISTRY_FILE: _decode_law_file(rename_map.REGISTRY_FILE, before_registry)[0],
        rename_map.LAW_FILE: _decode_law_file(rename_map.LAW_FILE, before_law)[0],
    }
    moves: list[tuple[str, str, int, int] | None] = []
    for edit in rmap.edits:
        steps = _resolve_law_pointer(docs.get(edit.file), edit.pointer) if edit.file in row_key else None
        is_int = isinstance(edit.from_, int) and isinstance(edit.to, int)
        owner = _law_value_at(docs[edit.file], steps[:-1]) if is_int and steps else None
        if not isinstance(owner, rename_map.JSONObject):
            moves.append(None)
            continue
        row = owner.vals.get(row_key[edit.file])
        assert isinstance(edit.from_, int) and isinstance(edit.to, int)
        moves.append((edit.file, row if isinstance(row, str) else "", edit.from_, edit.to))
    held = {move for move in moves if move is not None}
    refused = []
    for i, move in enumerate(moves):
        if move is None:
            continue
        file, row, from_, to = move
        if (other[file], row, from_, to) not in held:
            refused.append(
                f"edits[{i}]: min_wants of row {row} moves {from_} → {to} in {file} and not in {other[file]}"
            )
    return refused


def _decode_law_file(path: str, data: bytes) -> tuple[object, str]:
    """One side of a rule-J file, decoded as Go's decodeLawFile does; a duplicate key at any depth is refused."""
    try:
        text = data.decode("utf-8")
    except UnicodeDecodeError:
        return None, f"{path}: not JSON: invalid UTF-8"
    try:
        value, end = rename_map.decode_json_value(text, 0)
        end = rename_map.skip_json_whitespace(text, end)
        if end < len(text):
            if rename_map.next_json_token_valid(text, end):
                return None, f"{path}: not JSON: more than one top-level value"
            raise rename_map.NotJSON(f"invalid character {text[end]!r} after the top-level value at offset {end}")
    except rename_map.DuplicateJSONKey as err:
        return None, f"{path}: duplicate key {rename_map.go_quote(str(err.args[0]))}"
    except rename_map.NotJSON as err:
        return None, f"{path}: not JSON: {err}"
    return value, ""


@dataclasses.dataclass
class _RuleJFile:
    """One rule-J file under a map: the before side, its projection (the path forms, then the file's edits) and the
    after side; before and projected have one shape."""

    path: str
    rmap: rename_map.RenameMap
    anchor: PathFormsAnchor
    before: object
    projected: object
    after: object

    def path_forms(self, value: str) -> str:
        return apply_path_forms(self.path, value, self.rmap, self.anchor.module, self.anchor.tracked_before)

    def project_path_forms(self, value: object) -> object:
        """A copy of a decoded value with the path forms applied to every string value and, in rules.json only, to
        every object key."""
        match value:
            case str():
                return self.path_forms(value)
            case list():
                return [self.project_path_forms(element) for element in value]
            case rename_map.JSONObject():
                projected = rename_map.JSONObject()
                for key in value.keys:
                    projected_key = self.path_forms(key) if self.path == IMPORT_RULES_FILE else key
                    projected.keys.append(projected_key)
                    projected.vals[projected_key] = self.project_path_forms(value.vals[key])
                return projected
        return value

    def apply_edit(self, i: int, edit: rename_map.LawEdit) -> str:
        """Apply edits[i] to the projection: its pointer names a string value of the before side, from occurs there
        once (on its line when given), the after side changed that value, the path forms alone do not make the
        change, and the edited value passes the token rule. Returns the refusal, or "" when the edit is applied."""
        if isinstance(edit.from_, int) and isinstance(edit.to, int):
            return self.apply_integer_edit(i, edit)
        not_found = f'edits[{i}]: "{edit.from_}" not found in {self.path} {edit.pointer}'
        steps = _resolve_law_pointer(self.before, edit.pointer)
        if steps is None:
            return not_found
        original = _law_value_at(self.before, steps)
        if not isinstance(original, str):
            return not_found
        start, count = locate_in_value(original, edit.from_, edit.line)
        after_value = _law_value_at(self.after, steps)
        if count == 0:
            return not_found
        if isinstance(after_value, str) and after_value == original:
            return f"edits[{i}]: listed but {self.path} {edit.pointer} is unchanged"
        if count > 1:
            return f'edits[{i}]: "{edit.from_}" occurs {count} times in {self.path} {edit.pointer}; give its line'
        if self.path_forms(original) == replace_at(original, start, edit.from_, edit.to):
            return f"edits[{i}]: the path forms already make this change"
        current = _law_value_at(self.projected, steps)
        if not isinstance(current, str):
            current = ""
        start, count = locate_in_value(current, edit.from_, edit.line)
        if count != 1:
            return not_found
        edited = replace_at(current, start, edit.from_, edit.to)
        reason, is_rename = rename_pairing.token_rule(current, edited, rename_pairing.rename_pairs(self.rmap))
        if not is_rename:
            return f'edits[{i}]: "{edit.from_}" → "{edit.to}" is not a rename under this map ({reason})'
        self.projected = _set_law_value(self.projected, steps, edited)
        return ""

    def apply_integer_edit(self, i: int, edit: rename_map.LawEdit) -> str:
        """Apply an integer edit (a row's min_wants, schema 2) to the projection: the before side's value at its
        pointer is the JSON number from, written as from is (a boolean or 86.0 is not); no token rule applies, since
        there is no text. Returns the refusal, or "" when the edit is applied."""
        steps = _resolve_law_pointer(self.before, edit.pointer)
        held = "nothing" if steps is None else law_json(_law_value_at(self.before, steps))
        if steps is None or held != str(edit.from_):
            return f"edits[{i}]: {self.path} {edit.pointer} holds {held}, not {edit.from_}"
        self.projected = _set_law_value(self.projected, steps, rename_map.JSONNumber(str(edit.to)))
        return ""

    def compare_values(self, pointer: str, before: object, projected: object, after: object) -> list[str]:
        """One differ line per value under pointer where after differs from the projection, descending while both
        are objects with the same keys in the same order or arrays of one length."""
        projected_json, after_json = law_json(projected), law_json(after)
        if projected_json == after_json:
            return []
        match before, projected, after:
            case (rename_map.JSONObject(), rename_map.JSONObject(), rename_map.JSONObject()) if (
                projected.keys == after.keys
            ):
                differ: list[str] = []
                for k, key in enumerate(projected.keys):
                    token = key.replace("~", "~0").replace("/", "~1")
                    before_child = before.vals[before.keys[k]]
                    differ += self.compare_values(
                        f"{pointer}/{token}", before_child, projected.vals[key], after.vals[key]
                    )
                return differ
            case list(), list(), list() if len(projected) == len(after):
                differ = []
                for k, children in enumerate(zip(before, projected, after, strict=True)):
                    differ += self.compare_values(f"{pointer}/{k}", *children)
                return differ
        return [f"{self.path}: {pointer}: {law_json(before)} → {after_json}, want {projected_json}"]


def locate_in_value(value: str, from_: str, line: int) -> tuple[int, int]:
    """The start of from_'s first occurrence in value (counting only those starting on the 1-based line within value
    when line > 0) and the number of such occurrences, overlapping ones included."""
    start = count = 0
    offset = 0
    while offset <= len(value):
        k = value.find(from_, offset)
        if k < 0:
            break
        if line == 0 or value.count("\n", 0, k) + 1 == line:
            if count == 0:
                start = k
            count += 1
        offset = k + 1
    return start, count


def replace_at(value: str, start: int, from_: str, to: str) -> str:
    return value[:start] + to + value[start + len(from_) :]


def _resolve_law_pointer(value: object, pointer: str) -> list[int] | None:
    """The positions an RFC 6901 pointer passes in value: an object key's index in source order or an array index;
    None when the pointer names no value."""
    if pointer == "":
        return []
    if not pointer.startswith("/"):
        return None
    steps: list[int] = []
    for raw in pointer[1:].split("/"):
        token = raw.replace("~1", "/").replace("~0", "~")
        position = _law_child_position(value, token)
        if position is None:
            return None
        steps.append(position)
        value = _law_value_at(value, [position])
    return steps


def _law_child_position(value: object, token: str) -> int | None:
    """The position of one pointer token in an object or an array."""
    match value:
        case rename_map.JSONObject():
            return value.keys.index(token) if token in value.keys else None
        case list():
            if CANONICAL_INDEX.fullmatch(token) and int(token) < len(value):
                return int(token)
    return None


def _law_value_at(value: object, steps: list[int]) -> object:
    """The value at positions resolved on a value of the same shape; None (Go's nil) when there is none."""
    for position in steps:
        match value:
            case rename_map.JSONObject() if position < len(value.keys):
                value = value.vals[value.keys[position]]
            case list() if position < len(value):
                value = value[position]
            case _:
                return None
    return value


def _set_law_value(root: object, steps: list[int], value: object) -> object:
    """Set the value at positions resolved on root's shape; returns the root."""
    if not steps:
        return value
    position = steps[-1]
    match _law_value_at(root, steps[:-1]):
        case rename_map.JSONObject() as container:
            container.vals[container.keys[position]] = value
        case list() as container:
            container[position] = value
    return root


def law_json(value: object) -> str:
    """A decoded value as compact JSON, as Go's appendLawJSON writes it: object keys in source order, numbers as
    written, strings quoted as jsontext.AppendQuote does (only '"', '\\' and control characters escaped)."""
    match value:
        case None:
            return "null"
        case bool():
            return "true" if value else "false"
        case rename_map.JSONNumber():
            return value.text
        case str():
            return json.dumps(value, ensure_ascii=False)
        case list():
            return "[" + ",".join(law_json(element) for element in value) + "]"
        case rename_map.JSONObject():
            members = (f"{json.dumps(key, ensure_ascii=False)}:{law_json(value.vals[key])}" for key in value.keys)
            return "{" + ",".join(members) + "}"
    return ""
