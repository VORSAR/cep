"""The rows that run a moved module and the exact floors, for every Python group of a schema-2 map: each side's row
kinds of a moved module, read from that side's gate/registry.json against its tracked files, must be the same
multiset with no kind held twice after; and each pytests and proofs row whose scope lists another number of tracked
files after needs an integer min_wants edit in gate/registry.json and on its instrument in gate/law.json, to the
after count. The scopes check (gate/runner/rows/scopes.py) stays the run-time net."""

import dataclasses
import json
from collections.abc import Mapping, Sequence

from gate.bench import rename_map

# The wrapper families, by the script their command runs: a row of one is its family's kind; any other row's kind is
# its id.
FAMILIES = (("gate/runner/rows/pytests.py", "pytests"), ("gate/proofs/row.py", "proofs"))
# The kinds whose rows' floors are exact: min_wants is the number of tracked files the scope lists.
FLOOR_KINDS = ("pytests", "proofs")

GLOB_EXCLUDE = ":(glob,exclude)"
NO_ROW = "none"


@dataclasses.dataclass(frozen=True)
class Row:
    """One gate/registry.json row as this check reads it: its id, its kind, its index in rows, and its git scope's
    pathspecs, the included and the excluded ones (each written as an included :(glob) one)."""

    id: str
    kind: str
    index: int
    include: tuple[str, ...]
    exclude: tuple[str, ...]


def registry_rows(text: str) -> list[Row]:
    """Every row of a gate/registry.json text whose expected_scope is git's, in the file's order."""
    found = []
    for index, row in enumerate(json.loads(text).get("rows", [])):
        scope = row.get("expected_scope") or []
        if not scope or scope[0] != "git":
            continue
        command = row.get("command") or []
        kind = next((family for script, family in FAMILIES if script in command), row["id"])
        include = tuple(spec for spec in scope[1:] if not spec.startswith(GLOB_EXCLUDE))
        exclude = tuple(
            ":(glob)" + spec.removeprefix(GLOB_EXCLUDE) for spec in scope[1:] if spec.startswith(GLOB_EXCLUDE)
        )
        found.append(Row(row["id"], kind, index, include, exclude))
    return found


def holds(row: Row, path: str) -> bool:
    """Whether the row's scope names a path (git's pathspecs: an included one matches and no excluded one does)."""
    return rename_map.in_pathspecs(path, row.include) and not rename_map.in_pathspecs(path, row.exclude)


def listed(row: Row, tracked: Sequence[str]) -> int:
    """The number of tracked files the row's scope lists, as git ls-files counts them."""
    return sum(1 for path in tracked if holds(row, path))


def _holders(rows: Sequence[Row], tracked: frozenset[str], path: str) -> list[Row]:
    return [row for row in rows if path in tracked and holds(row, path)]


def runner_rows(
    before_registry: str,
    after_registry: str,
    before_tracked: Sequence[str],
    after_tracked: Sequence[str],
    moved: Mapping[str, str],
) -> tuple[list[str], list[str]]:
    """(printed, differ) for each moved module p → p': per kind, sorted, "<p> -> <p'>: <kind>: <before rows> -> <after
    rows>" (the rows joined by ", ", "none" for no row); a difference when the two sides' kind multisets differ, and
    one for each kind two rows hold at the after side."""
    before_rows, after_rows = registry_rows(before_registry), registry_rows(after_registry)
    before_set, after_set = frozenset(before_tracked), frozenset(after_tracked)
    printed: list[str] = []
    differ: list[str] = []
    for old, new in sorted(moved.items()):
        before_held, after_held = _holders(before_rows, before_set, old), _holders(after_rows, after_set, new)
        for kind in sorted({row.kind for row in (*before_held, *after_held)}):
            ids = [
                ", ".join(row.id for row in held if row.kind == kind) or NO_ROW for held in (before_held, after_held)
            ]
            printed.append(f"{old} -> {new}: {kind}: {ids[0]} -> {ids[1]}")
        before_kinds = sorted(row.kind for row in before_held)
        after_kinds = sorted(row.kind for row in after_held)
        if before_kinds != after_kinds:
            differ.append(f"rows {old} -> {new}: before [{', '.join(before_kinds)}]; after [{', '.join(after_kinds)}]")
        for kind in sorted(set(after_kinds)):
            twice = [row.id for row in after_held if row.kind == kind]
            if len(twice) > 1:
                differ.append(f"rows {new}: {kind} rows {twice[0]} and {twice[1]} each run it")
    return printed, differ


def _floor_edits(
    rmap: rename_map.RenameMap, rows: Sequence[Row], before_law: str
) -> list[tuple[int, str, str, rename_map.LawEdit]]:
    """Each integer min_wants edit of the map: (its index, its file, the row it moves, the edit); a law pointer names
    an instrument, whose row is its "row"."""
    by_index = {row.index: row.id for row in rows}
    instruments = json.loads(before_law).get("instruments", []) if before_law else []
    found = []
    for i, edit in enumerate(rmap.edits):
        if not isinstance(edit.to, int) or edit.file not in (rename_map.REGISTRY_FILE, rename_map.LAW_FILE):
            continue
        parts = edit.pointer.split("/")
        if len(parts) != 4 or parts[3] != "min_wants" or not parts[2].isdigit():
            continue
        k = int(parts[2])
        if edit.file == rename_map.REGISTRY_FILE and parts[1] == "rows" and k in by_index:
            found.append((i, edit.file, by_index[k], edit))
        elif edit.file == rename_map.LAW_FILE and parts[1] == "instruments" and k < len(instruments):
            found.append((i, edit.file, str(instruments[k].get("row", "")), edit))
    return found


def floor_differences(
    before_registry: str,
    after_registry: str,
    before_law: str,
    before_tracked: Sequence[str],
    after_tracked: Sequence[str],
    rmap: rename_map.RenameMap,
) -> list[str]:
    """The floors: each pytests and proofs row of the after registry whose scope lists another number of tracked files
    than before needs an integer min_wants edit on it in gate/registry.json and on its instrument in gate/law.json;
    every such edit's to must be the row's after count. The registry pointers index the before registry's rows."""
    before_rows = {row.id: row for row in registry_rows(before_registry)}
    after_rows = [row for row in registry_rows(after_registry) if row.kind in FLOOR_KINDS]
    edits = _floor_edits(rmap, list(before_rows.values()), before_law)
    differ: list[str] = []
    for row in after_rows:
        before_row = before_rows.get(row.id, row)
        before_count, after_count = listed(before_row, before_tracked), listed(row, after_tracked)
        files = {file for _, file, row_id, _ in edits if row_id == row.id}
        if before_count != after_count and files != {rename_map.REGISTRY_FILE, rename_map.LAW_FILE}:
            differ.append(
                f"floors: {row.id}: its scope lists {before_count} files before and {after_count} after, and no "
                "edit moves its min_wants"
            )
    after_counts = {row.id: listed(row, after_tracked) for row in after_rows}
    for i, _, row_id, edit in edits:
        if row_id in after_counts and edit.to != after_counts[row_id]:
            differ.append(
                f"edits[{i}]: {row_id} min_wants {edit.to}, but its scope lists {after_counts[row_id]} tracked files "
                "after"
            )
    return differ
