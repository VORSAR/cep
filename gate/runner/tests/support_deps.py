"""Builders of the deps register (tools/deps-allowlist.json) the deps and vulns tests read: one entry, and the
register's text holding the entries given."""

import json

SPRINT = "S1.1c-1"
REF = "docs/sprints/decisions.md#owner-decisions-2026-11-11"


def entry(module: str, version: str = "v1.0.0", license: str = "MIT") -> dict:
    return {
        "module": module,
        "version": version,
        "scope": "runtime",
        "license": license,
        "approved": "2026-11-11",
        "why": "a fixture",
        "sprint": SPRINT,
        "ref": REF,
    }


def listing(*entries: dict, schema: int = 1, note: str | None = "a fixture") -> str:
    data: dict = {"schema": schema, "modules": list(entries)}
    if note is not None:
        data["note"] = note
    return json.dumps(data)
