"""The vulndb fetch tests' shared fixtures: the clock, the earlier copy, a consistent database and a serving `get`."""

import io
import zipfile
from datetime import UTC, datetime

NOW = datetime(2026, 11, 13, 9, 30, 15, tzinfo=UTC)
NOW_TEXT = "2026-11-13T09:30:15Z"
URL = "https://vuln.go.dev/vulndb.zip"
EARLIER_ZIP = b"PK-the-earlier-copy"
EARLIER_STAMP = b'{"fetched":"2026-11-10T00:00:00Z","sha256":"00","url":"https://vuln.go.dev/vulndb.zip"}\n'


def database(members: dict[str, bytes]) -> bytes:
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        for name, data in members.items():
            z.writestr(name, data)
    return buf.getvalue()


# A consistent one-entry database: the fetch runs the row's format check before it replaces anything, so the
# indexes are non-empty and agree with the entry, as vuln.go.dev's do.
GOOD = database(
    {
        "index/db.json": b'{"modified": "2026-11-11T02:51:11Z"}',
        "index/modules.json": (
            b'[{"path": "example.com/a", "vulns": [{"id": "GO-2099-0001", "modified": "2026-11-11T02:51:11Z"}]}]'
        ),
        "index/vulns.json": b'[{"id": "GO-2099-0001", "modified": "2026-11-11T02:51:11Z", "aliases": []}]',
        "ID/GO-2099-0001.json": (
            b'{"id": "GO-2099-0001", "modified": "2026-11-11T02:51:11Z", "affected": [{"package": {"name": '
            b'"example.com/a", "ecosystem": "Go"}, "ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, '
            b'{"fixed": "1.0.1"}]}]}]}'
        ),
    }
)


def serving(body: bytes, *, chunk: int = 1 << 20):
    """A `get` that records each URL asked and streams `body` into the sink, chunk by chunk."""
    asked: list[str] = []

    def get(url: str, sink) -> None:
        asked.append(url)
        for at in range(0, len(body), chunk):
            sink.write(body[at : at + chunk])

    return get, asked
