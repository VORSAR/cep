"""Shared helpers of the vulns row's tests: the fixed clock, the build lists `gomods.load` is faked to return, the
vulnerability database entries and archives the row reads, and the row's world: a clean copy, a register and an empty
waivers list."""

import hashlib
import io
import json
import os
import zipfile
from datetime import UTC, datetime, timedelta
from unittest import mock

from gate.runner import vulndb
from gate.runner.rows import gomods, vulns
from gate.runner.tests import support
from gate.runner.tests.support_deps import entry, listing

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


ENTRY_ID = "GO-2099-0100"
AFFECTED = "example.com/not-in-the-tree"


def clean_db() -> bytes:
    """One entry, affecting a module no fake build list selects; the index files agreeing with it."""
    modified = stamp_time(NOW - timedelta(days=3))
    osv = {
        "id": ENTRY_ID,
        "modified": modified,
        "affected": [
            {
                "package": {"name": AFFECTED, "ecosystem": "Go"},
                "ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "1.0.1"}]}],
            }
        ],
    }
    members = {
        "index/db.json": {"modified": modified},
        "index/modules.json": [{"path": AFFECTED, "vulns": [{"id": ENTRY_ID, "modified": modified}]}],
        "index/vulns.json": [{"id": ENTRY_ID, "modified": modified, "aliases": []}],
        f"ID/{ENTRY_ID}.json": osv,
    }
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        for name, value in members.items():
            z.writestr(name, json.dumps(value))
    return buf.getvalue()


class Scan(support.GateTest):
    """The vulns row's world: a clean copy, a register and an empty waivers list, with gomods.load faked; it holds
    no test, so each class built on it runs only its own."""

    def setUp(self) -> None:
        super().setUp()
        self.copy = os.path.join(self.root, "vulndb")
        os.makedirs(os.path.join(self.repo, "tools", "allowlists"))
        os.mkdir(self.copy)
        with open(os.path.join(self.repo, "tools", "deps-allowlist.json"), "w", encoding="utf-8") as f:
            f.write(listing(entry("example.com/dep")))
        with open(os.path.join(self.repo, vulns.WAIVERS), "w", encoding="utf-8") as f:
            json.dump({"schema": 1, "note": "the vulns row's exemptions", "rule": "vulns", "entries": []}, f)
        body = clean_db()
        with open(os.path.join(self.copy, "vulndb.zip"), "wb") as f:
            f.write(body)
        with open(os.path.join(self.copy, "stamp.json"), "w", encoding="utf-8") as f:
            stamp = {
                "fetched": stamp_time(NOW - timedelta(days=1)),
                "sha256": hashlib.sha256(body).hexdigest(),
                "url": vulndb.CANONICAL_URL,
            }
            json.dump(stamp, f)

    def scan(self, result: gomods.Loaded) -> tuple[list[str], list[str]]:
        with mock.patch.object(gomods, "load", lambda row_dir, env: result):
            return vulns.scan(self.run_dir, {}, repo=self.repo, copy_root=self.copy, now=NOW)

    def waive(self, *targets: str) -> None:
        entries = [
            {
                "target": target,
                "kind": "TEMP",
                "reason": "a planted exemption",
                "sprint": "S1.1c-5",
                "expiry": (NOW + timedelta(days=10)).date().isoformat(),
                "issue": "S1.1c-5-4",
            }
            for target in targets
        ]
        with open(os.path.join(self.repo, vulns.WAIVERS), "w", encoding="utf-8") as f:
            json.dump({"schema": 1, "note": "the vulns row's exemptions", "rule": "vulns", "entries": entries}, f)
