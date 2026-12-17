"""The leftover scan's harness, for the tests of the scan and of the patterns and fragments it reads: the scan's two
lists for one map over texts held in memory."""

import json

from gate.bench import rename_editscope, rename_map, rename_scopes


def scan(
    sources: dict[str, str],
    after_texts: dict[str, str],
    before_texts: dict[str, str] | None = None,
    **lists: object,
) -> tuple[list[str], list[str]]:
    """The scan's two lists; the before side's texts are the after side's unless given (an unchanged file)."""
    rmap = rename_map.load_map("m.json", json.dumps({"schema": 1, "commit": "c", **lists}).encode())
    index = rename_scopes.index_modules(sources)
    resolved, refused = rename_scopes.resolve_entries(index, rmap)
    if refused:
        raise AssertionError(refused)
    before = after_texts if before_texts is None else before_texts
    return rename_editscope.scan_refusals(index, before, after_texts, rmap, resolved)
