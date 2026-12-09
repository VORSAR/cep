"""Shared helpers of the vulns row's tests: the fixed clock, the build lists `gomods.load` is faked to return, and the
vulnerability database entries and archives the row reads."""

import io
import json
import zipfile
from datetime import UTC, datetime, timedelta

from gate.runner.rows import gomods

NOW = datetime(2026, 11, 13, 12, 0, 0, tzinfo=UTC)


def stamp_time(moment: datetime) -> str:
    return moment.strftime("%Y-%m-%dT%H:%M:%SZ")


def loaded(*modules: gomods.Module) -> gomods.Loaded:
    return gomods.Loaded(
        modules=modules,
        versions={".": {m.path: m.version for m in modules}, "gate/proofs": {}},
        graph=frozenset(m.path for m in modules),
        go_version="go1.27.4",
        errors=(),
    )


MODIFIED = stamp_time(NOW - timedelta(days=3))


def osv(entry_id: str, module: str, fixed: str, **extra: object) -> dict:
    return {
        "id": entry_id,
        "modified": MODIFIED,
        "affected": [
            {
                "package": {"name": module, "ecosystem": "Go"},
                "ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": fixed}]}],
            }
        ],
        **extra,
    }


def db_members(*entries: dict, modified: str = MODIFIED) -> dict[str, object]:
    """A database whose index files agree with `entries`."""
    by_module: dict[str, list[dict]] = {}
    for e in entries:
        for block in e["affected"]:
            by_module.setdefault(block["package"]["name"], []).append({"id": e["id"], "modified": MODIFIED})
    members: dict[str, object] = {
        "index/db.json": {"modified": modified},
        "index/modules.json": [{"path": p, "vulns": v} for p, v in sorted(by_module.items())],
        "index/vulns.json": [{"id": e["id"], "modified": MODIFIED, "aliases": []} for e in entries],
    }
    for e in entries:
        members[f"ID/{e['id']}.json"] = e
    return members


def zip_of(members: dict[str, object], compression: int = zipfile.ZIP_DEFLATED) -> bytes:
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", compression) as z:
        for name, value in members.items():
            z.writestr(name, json.dumps(value))
    return buf.getvalue()
