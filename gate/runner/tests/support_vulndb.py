"""Fixtures of the vulnerability copy check (gate/runner/vulndb.py): OSV entries and their version ranges, a small clean
database by member name, and the stamp that records its fetch."""

import json

from gate.runner import vulndb

SHA = "ab" * 32
ROOT = "/home/dev/.cache/vorsar/cep/vulndb"  # the copy's directory, as the fault texts name it


def db_entry(entry_id: str, *blocks: tuple[str, list | None], withdrawn: str | None = None) -> dict:
    """A synthetic OSV entry: each block (package name, ranges or None for no `ranges` key)."""
    affected = []
    for name, ranges in blocks:
        block: dict = {"package": {"name": name, "ecosystem": "Go"}}
        if ranges is not None:
            block["ranges"] = ranges
        affected.append(block)
    out = {"schema_version": "1.3.1", "id": entry_id, "modified": "2026-11-01T00:00:00Z", "affected": affected}
    if withdrawn:
        out["withdrawn"] = withdrawn
    return out


def semver(*events: dict) -> list[dict]:
    return [{"type": "SEMVER", "events": list(events)}]


def member_db(**over: object) -> dict[str, bytes]:
    """A small clean database: one x/net entry, its index lines, db.json modified two days before NOW."""
    e = db_entry("GO-2099-0100", ("golang.org/x/net", semver({"introduced": "0"}, {"fixed": "0.62.0"})))
    members: dict[str, object] = {
        "index/db.json": {"modified": "2026-11-11T02:51:11Z"},
        "index/modules.json": [
            {
                "path": "golang.org/x/net",
                "vulns": [{"id": "GO-2099-0100", "modified": "2026-11-01T00:00:00Z", "fixed": "0.62.0"}],
            }
        ],
        "index/vulns.json": [{"id": "GO-2099-0100", "modified": "2026-11-01T00:00:00Z", "aliases": []}],
        "ID/GO-2099-0100.json": e,
    }
    members.update(over)
    return {k: v if isinstance(v, bytes) else json.dumps(v).encode() for k, v in members.items() if v is not None}


def stamp(**over: object) -> dict:
    return {"fetched": "2026-11-12T08:00:00Z", "sha256": SHA, "url": vulndb.CANONICAL_URL, **over}
