"""The edit scope's harness, for the tests of the edit scope and of the patterns and fragments it covers: the refusals
for one map over texts held in memory."""

import json

from gate.bench import rename_editscope, rename_map, rename_scopes


def scan(
    sources: dict[str, str], before_texts: dict[str, str], after_texts: dict[str, str], **lists: object
) -> list[str]:
    """The scan's refused list for one map over the given sides."""
    rmap = rename_map.load_map("m.json", json.dumps({"schema": 1, "commit": "c", **lists}).encode())
    index = rename_scopes.index_modules(sources)
    resolved, refused = rename_scopes.resolve_entries(index, rmap)
    if refused:
        raise AssertionError(refused)
    return rename_editscope.scan_refusals(index, before_texts, after_texts, rmap, resolved)[0]
