"""The vulns row's judgement without a planted world: `scan` with `gomods.load` faked, the copy's members read under
failures and a bound on the bytes they decompress to, and a tool's build information.

Every world the driver can build imports x/mod, x/tools and x/exp, so the empty module set is proved here: the
loader returns no module and no error, and the row is red by name, `vulns: no module read`, never green on a scan
that read nothing. The positive witness first: the same copy and files with one module read is green.
"""

import errno
import hashlib
import io
import json
import os
import tracemalloc
import unittest
import zipfile
import zlib
from datetime import timedelta
from unittest import mock

from gate.runner import vulndb
from gate.runner.rows import gomods, vulns
from gate.runner.tests import support, support_vulndb
from gate.runner.tests.support_deps import entry, listing
from gate.runner.tests.support_rows_vulns import (
    AFFECTED,
    ENTRY_ID,
    NOW,
    Scan,
    db_members,
    loaded,
    osv,
    stamp_time,
    zip_of,
)
from gate.toolchain import manifest


class VulnsScan(Scan):
    """vulns.scan over the copy: one module read and no finding is green, an empty module set is red."""

    def test_one_module_read_and_no_finding_is_green(self):
        # The positive witness: this copy, register and waivers list give no fault once a module is read.
        dep = gomods.Module("example.com/dep", "v1.0.0", "", "", "", True)
        faults, lines = self.scan(loaded(dep))
        self.assertEqual(faults, [])
        self.assertTrue(any("1 entries; 1 modules (1 built); stdlib and toolchain at go1.27.4" in x for x in lines))

    def test_an_empty_module_set_is_red_by_name(self):
        # An empty module set is `vulns: no module read`, never a clean scan of nothing.
        faults, _ = self.scan(loaded())
        self.assertEqual(faults, ["vulns: no module read"])


class Exempt(Scan):
    """An exemption matching no finding is red on a complete scan (rows/vulns.py `scan`: `vulns: <target> matches
    nothing: remove it`, judged when `complete`); this test pins it for the module pairs and for a declared tool's
    pair."""

    def test_an_exemption_matching_no_finding_is_red(self):
        dep = gomods.Module("example.com/dep", "v1.0.0", "", "", "", True)
        hit = gomods.Module(AFFECTED, "v1.0.0", "", "", "", True)
        self.waive(f"{ENTRY_ID} {AFFECTED}")
        self.assertEqual(self.scan(loaded(hit))[0], [])  # witness: the exemption silences its finding
        for target in (f"{ENTRY_ID} {AFFECTED}", f"{ENTRY_ID} golangci-lint"):
            with self.subTest(target=target):
                self.waive(target)
                faults, _ = self.scan(loaded(dep))
                self.assertEqual(faults, [f"vulns: {target} matches nothing: remove it"])


class UnreadableCopyFile(Scan):
    """A file of the copy that exists but cannot be read (a directory in its place) is one named fault, never a
    traceback out of scan; an unreadable vulndb.zip or stamp.json leaves the copy unscanned."""

    def scan_faults(self, name: str) -> list[str]:
        path = os.path.join(self.copy, name)
        if os.path.exists(path):
            os.remove(path)
        os.mkdir(path)
        dep = gomods.Module("example.com/dep", "v1.0.0", "", "", "", True)
        try:
            faults, self.lines = self.scan(loaded(dep))
        except OSError as e:  # the row died with a traceback and no named fault
            self.fail(f"scan raised {e!r}")
        return faults

    def unreadable(self, name: str) -> str:
        return f"vulns: cannot read {os.path.join(self.copy, name)}: {os.strerror(errno.EISDIR)}: run make vulndb"

    def test_a_directory_in_place_of_the_zip_is_named(self):
        self.assertEqual(self.scan_faults("vulndb.zip"), [self.unreadable("vulndb.zip")])

    def test_a_directory_in_place_of_the_stamp_is_named_and_the_copy_is_not_scanned(self):
        self.assertEqual(self.scan_faults("stamp.json"), [self.unreadable("stamp.json")])
        self.assertFalse(any(" entries; " in x for x in self.lines), self.lines)

    def test_a_directory_in_place_of_the_fetch_error_is_named_and_the_copy_is_scanned(self):
        self.assertEqual(self.scan_faults("fetch-error.txt"), [self.unreadable("fetch-error.txt")])
        self.assertTrue(any("1 entries; 1 modules (1 built)" in x for x in self.lines), self.lines)


TESTDATA = os.path.join(support.REPO, "gate", "runner", "testdata", "buildinfo")
TOOL = "golangci-lint"
PIN = "v2.15.0"


def recorded(platform: str) -> str:
    with open(os.path.join(TESTDATA, f"golangci-lint.{platform}.txt"), "rb") as f:
        return f.read().decode("utf-8")


def minimal(*lines: str, go: str = "go1.27.0") -> str:
    head = [f"/c/x: {go}", "\tpath\tgithub.com/golangci/golangci-lint/v2/cmd/golangci-lint"]
    return "\n".join([*head, *lines, "\tbuild\tCGO_ENABLED=0", ""])


MOD = f"\tmod\tgithub.com/golangci/golangci-lint/v2\t{PIN}\t"
DEP = "\tdep\texample.com/a\tv1.0.0\th1:AAAA="


class BuildInfo(unittest.TestCase):
    """`go version -m <tool>` read; every refusal is named and gives no info."""

    def assert_red(self, code: int, text: str, *needles: str, pinned: str = PIN) -> None:
        info, faults = vulns.build_info(TOOL, pinned, code, text)
        self.assertIsNone(info)
        self.assertTrue(faults)
        for needle in (TOOL, *needles):
            self.assertTrue(any(needle in f for f in faults), (needle, faults))

    def test_exit_nonzero_is_red(self):
        self.assertIsNotNone(vulns.build_info(TOOL, PIN, 0, minimal(MOD, DEP))[0])  # witness
        self.assert_red(1, minimal(MOD, DEP), "exit 1")

    def test_no_go_line_is_red(self):
        for first in ("", "/c/x:", "/c/x: not-a-version", "\tpath\tx"):
            with self.subTest(first=first):
                self.assert_red(0, "\n".join([first, MOD, DEP, ""]))

    def test_devel_go_is_red(self):
        self.assert_red(0, minimal(MOD, DEP, go="devel go1.28-0123abcd"), "devel go1.28-0123abcd")

    def test_an_experiment_suffix_is_red_naming_the_version(self):
        # vulndb.go_version refuses the suffix (test_vulndb's GoVersion pins it): never a silent strip.
        info, faults = vulns.build_info(TOOL, PIN, 0, minimal(MOD, DEP, go="go1.27.0 X:boringcrypto"))
        self.assertIsNone(info)
        self.assertEqual(
            faults, [f"vulns: {TOOL}: go version -m: the Go version 'go1.27.0 X:boringcrypto' cannot be ordered"]
        )

    def test_no_mod_line_is_red(self):
        self.assert_red(0, minimal(DEP), "mod")

    def test_an_empty_main_module_sum_is_accepted(self):
        for platform in ("darwin-arm64", "linux-amd64"):
            with self.subTest(platform=platform):
                info, faults = vulns.build_info(TOOL, PIN, 0, recorded(platform))
                self.assertEqual(faults, [])
                self.assertEqual((info.go_version, info.main_version, len(info.deps)), ("go1.27.0", PIN, 207))
                self.assertEqual(info.deps["golang.org/x/tools"], "v0.52.0")

    def test_mod_version_not_the_pin_is_red(self):
        self.assert_red(0, recorded("darwin-arm64"), "v2.15.0", "v2.15.1", pinned="v2.15.1")

    def test_zero_deps_is_red(self):
        self.assert_red(0, minimal(MOD), "dep")

    def test_a_replacement_is_applied(self):
        # As the engine scan does (rows/vulns.py `_module_map`): the replacement's path at its version.
        text = minimal(MOD, DEP, "\tdep\texample.com/b\tv1.0.0\th1:BBBB=", "\t=>\texample.com/c\tv2.0.0\th1:CCCC=")
        info, faults = vulns.build_info(TOOL, PIN, 0, text)
        self.assertEqual(faults, [])
        self.assertEqual(info.deps, {"example.com/a": "v1.0.0", "example.com/c": "v2.0.0"})

    def test_the_pair_names_the_tool(self):
        info = vulns.BuildInfo("go1.27.0", PIN, {"example.com/a": "v1.0.0"})
        entries = [
            {
                "id": "GO-2099-0201",
                "affected": [{"package": {"name": "stdlib", "ecosystem": "Go"}, "ranges": SEMVER_FIX}],
            },
            {
                "id": "GO-2099-0202",
                "affected": [{"package": {"name": "example.com/a", "ecosystem": "Go"}, "ranges": SEMVER_FIX}],
            },
            {
                "id": "GO-2099-0203",
                "affected": [{"package": {"name": "toolchain", "ecosystem": "Go"}, "ranges": SEMVER_FIX}],
            },
        ]
        found, faults = vulns.binary_findings(TOOL, info, entries)
        self.assertEqual(faults, [])
        self.assertEqual([pair for pair, _ in found], [f"GO-2099-0202 {TOOL}", f"GO-2099-0201 {TOOL}"])
        self.assertEqual([f.module for _, f in found], ["example.com/a", "stdlib"])

    def test_covered_counts_tools_json_once_whatever_it_declares(self):
        # The six database and module files plus tools.json, against the scope's seven, however many binaries
        # tools.json declares; tools.json unread is not counted.
        def tool(name: str, go_built: bool) -> manifest.Tool:
            return manifest.Tool(
                name, "1", name, ".", (name,), name, "u", "a" * 64, "s/", {}, "t" * 64, go_built=go_built
            )

        self.assertEqual(vulns.COVERED, 6)
        for declared in ([], [TOOL], [TOOL, "other"]):
            with self.subTest(declared=declared):
                tools = [tool("ruff", False), *(tool(name, True) for name in declared)]
                self.assertEqual(sum(t.go_built for t in tools), len(declared))  # witness: as many as named
                self.assertEqual(vulns.covered(tools), 7)
        self.assertEqual(vulns.covered(None), 6)


SEMVER_FIX = [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "99.0.0"}]}]


EXAMPLE_DEP = gomods.Module("example.com/dep", "v1.0.0", "", "", "", True)


class _Raising:
    """A zip whose every `open` raises `error` (the member's bytes as zipfile would fail on them)."""

    def __init__(self, error: BaseException) -> None:
        self.error = error

    def open(self, name: str):
        raise self.error

    def namelist(self) -> list[str]:
        return []


class MemberUnreadable(support.GateTest):
    """A member whose read fails is `vulns: member <name> cannot be read: <why>`, never a crash."""

    def test_copy_read_turns_every_read_failure_into_member_unreadable(self):
        for error in (
            zipfile.BadZipFile("Bad CRC-32 for file 'ID/GO-2099-0200.json'"),
            zlib.error("Error -3 while decompressing data: invalid code lengths set"),
            EOFError("Compressed file ended before the end-of-stream marker was reached"),
            RuntimeError("File 'ID/GO-2099-0200.json' is encrypted, password required for extraction"),
            NotImplementedError("That compression method is not supported"),
            ValueError("bad"),
            OSError("I/O error"),
        ):
            with self.subTest(type(error).__name__):
                copy = vulns.VulndbCopy("/x", zip=_Raising(error))
                with self.assertRaises(vulndb.MemberUnreadable) as caught:
                    copy.read("ID/GO-2099-0200.json")
                self.assertEqual(caught.exception.name, "ID/GO-2099-0200.json")
                self.assertIn(str(error), caught.exception.why)

    def test_a_missing_member_is_still_none_the_witness(self):
        copy = vulns.VulndbCopy("/x", zip=_Raising(KeyError("ID/GO-2099-0200.json")))
        self.assertIsNone(copy.read("ID/GO-2099-0200.json"))

    def test_check_db_names_an_unreadable_member(self):
        members = support_vulndb.member_db()

        def read(name: str) -> bytes | None:
            if name == "ID/GO-2099-0100.json":
                raise vulndb.MemberUnreadable(name, "Bad CRC-32 for file 'ID/GO-2099-0100.json'")
            return members.get(name)

        faults = vulndb.check_db(
            read,
            sorted(members),
            support_vulndb.stamp(),
            root=support_vulndb.ROOT,
            zip_sha256=support_vulndb.SHA,
            now=NOW,
        )
        self.assertEqual(
            faults,
            ["vulns: member ID/GO-2099-0100.json cannot be read: Bad CRC-32 for file 'ID/GO-2099-0100.json'"],
        )

    def test_an_unreadable_db_json_is_named_once(self):
        members = support_vulndb.member_db()

        def read(name: str) -> bytes | None:
            if name == vulndb.DB_JSON:
                raise vulndb.MemberUnreadable(name, "Error -3 while decompressing data")
            return members.get(name)

        faults = vulndb.check_db(
            read,
            sorted(members),
            support_vulndb.stamp(),
            root=support_vulndb.ROOT,
            zip_sha256=support_vulndb.SHA,
            now=NOW,
        )
        self.assertEqual(faults, ["vulns: member index/db.json cannot be read: Error -3 while decompressing data"])

    def test_entries_of_marks_the_scan_incomplete(self):
        body = zip_of(db_members(osv("GO-2099-0200", "example.com/dep", "1.0.1")))
        entries, complete = vulns.entries_of(vulns.VulndbCopy("/x", zip=zipfile.ZipFile(io.BytesIO(body))))
        self.assertEqual((len(entries), complete), (1, True))  # the witness: the same copy read whole
        real = zipfile.ZipFile(io.BytesIO(body))

        def open_(name: str):
            if name == "ID/GO-2099-0200.json":
                raise zlib.error("Error -3 while decompressing data: invalid code lengths set")
            return real.open(name)

        self.assertEqual(vulns.entries_of(vulns.VulndbCopy("/x", zip=mock.Mock(open=open_))), ([], False))


class _Row(support.GateTest):
    """The row with gomods.load faked (support_rows_vulns' Scan), a register, and the waivers in WAIVERS."""

    scan = Scan.scan
    WAIVERS: tuple[dict, ...] = ()

    def setUp(self) -> None:
        super().setUp()
        self.copy = os.path.join(self.root, "vulndb")
        os.makedirs(os.path.join(self.repo, "tools", "allowlists"))
        os.mkdir(self.copy)
        with open(os.path.join(self.repo, "tools", "deps-allowlist.json"), "w", encoding="utf-8") as f:
            f.write(listing(entry("example.com/dep")))
        with open(os.path.join(self.repo, vulns.WAIVERS), "w", encoding="utf-8") as f:
            listed = {"schema": 1, "note": "the vulns row's exemptions", "rule": "vulns", "entries": list(self.WAIVERS)}
            json.dump(listed, f)


class NoStampBesideAZip(_Row):
    """With a zip present "no stamp" is an integrity fault the `vulndb` waiver never silences."""

    WAIVERS = (
        {
            "target": "vulndb",
            "kind": "TEMP",
            "reason": "vuln.go.dev is down",
            "sprint": "S1.1c-4",
            "expiry": "2026-12-01",
            "issue": "S1.1c-4-9",
        },
    )

    def test_no_zip_and_no_stamp_is_exempted_the_witness(self):
        faults, lines = self.scan(loaded(EXAMPLE_DEP))
        self.assertEqual(faults, [])
        self.assertTrue(any(line.startswith("vulns: not scanned: vulns: no vulndb.zip at ") for line in lines), lines)

    def test_a_zip_with_no_stamp_is_red_under_the_vulndb_waiver(self):
        with open(os.path.join(self.copy, "vulndb.zip"), "wb") as f:
            f.write(zip_of(db_members(osv("GO-2099-0400", "example.com/other", "1.0.1"))))
        faults, _ = self.scan(loaded(EXAMPLE_DEP))
        self.assertIn(f"vulns: no stamp.json at {self.copy}: run make vulndb", faults)


class CorruptMemberRow(_Row):
    """A member that cannot be read, through the row: a deflate stream broken inside a member is one named line and an
    incomplete scan."""

    def test_a_broken_deflate_stream_is_a_named_line(self):
        members = db_members(osv("GO-2099-0500", "example.com/dep", "1.0.1"))
        name = "ID/GO-2099-0500.json"
        good = zip_of(members)
        body = bytearray(good)
        info = zipfile.ZipFile(io.BytesIO(good)).getinfo(name)
        start = info.header_offset + 30 + len(info.filename) + len(info.extra)
        body[start : start + 4] = b"\xff\xff\xff\xff"  # the member's deflate stream, its central entry intact
        with open(os.path.join(self.copy, "vulndb.zip"), "wb") as f:
            f.write(bytes(body))
        with open(os.path.join(self.copy, "stamp.json"), "w", encoding="utf-8") as f:
            json.dump(
                {
                    "fetched": stamp_time(NOW - timedelta(days=1)),
                    "sha256": hashlib.sha256(bytes(body)).hexdigest(),
                    "url": vulndb.CANONICAL_URL,
                },
                f,
            )
        faults, _ = self.scan(loaded(EXAMPLE_DEP))
        self.assertTrue(any(f.startswith(f"vulns: member {name} cannot be read: ") for f in faults), faults)


def _bulky(entries: int, size: int) -> bytes:
    """A consistent database of `entries` entries, each padded with whitespace to `size` decompressed bytes."""
    ids = [f"GO-2099-{n:04d}" for n in range(entries)]
    body = io.BytesIO()
    with zipfile.ZipFile(body, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr(vulndb.DB_JSON, json.dumps({"modified": "2026-11-12T00:00:00Z"}))
        z.writestr(
            vulndb.MODULES_JSON,
            json.dumps(
                [{"path": "example.com/x", "vulns": [{"id": i, "modified": "2026-11-12T00:00:00Z"} for i in ids]}]
            ),
        )
        z.writestr(vulndb.VULNS_JSON, json.dumps([{"id": i, "modified": "2026-11-12T00:00:00Z"} for i in ids]))
        for i in ids:
            text = json.dumps(
                {"id": i, "modified": "2026-11-12T00:00:00Z", "affected": [{"package": {"name": "example.com/x"}}]}
            )
            z.writestr(f"ID/{i}.json", text + " " * (size - len(text)))
    return body.getvalue()


class TotalCap(support.GateTest):
    """The decompressed bytes read across one copy are bounded, a named fault past the bound."""

    STAMP = {"fetched": "2026-11-12T08:00:00Z", "sha256": support_vulndb.SHA, "url": vulndb.CANONICAL_URL}

    def copy(self, body: bytes) -> vulns.VulndbCopy:
        return vulns.VulndbCopy("/x", zip=zipfile.ZipFile(io.BytesIO(body)))

    def check(self, copy: vulns.VulndbCopy) -> list[str]:
        names = sorted(copy.zip.namelist())
        return vulndb.check_db(
            copy.read, names, self.STAMP, root=support_vulndb.ROOT, zip_sha256=support_vulndb.SHA, now=NOW
        )

    def test_the_total_cap_is_eight_fetch_caps(self):
        self.assertEqual(vulndb.TOTAL_CAP, 8 * vulndb.FETCH_CAP)  # 512 MiB

    def test_a_copy_under_the_cap_is_clean_the_witness(self):
        copy = self.copy(_bulky(4, 1 << 19))  # 2 MiB of entries
        with mock.patch.object(vulndb, "TOTAL_CAP", 3 << 20):
            self.assertEqual(self.check(copy), [])
            self.assertEqual(len(vulns.entries_of(copy)[0]), 4)

    def test_a_copy_past_the_cap_is_one_named_fault_and_an_incomplete_scan(self):
        copy = self.copy(_bulky(8, 1 << 19))  # 4 MiB of entries
        with mock.patch.object(vulndb, "TOTAL_CAP", 3 << 20):
            faults = self.check(copy)
            self.assertEqual(faults.count("vulns: the copy decompresses past 3 MiB: run make vulndb"), 1, faults)
            self.assertFalse(vulns.entries_of(copy)[1])

    def test_each_member_counts_once(self):
        copy = self.copy(_bulky(4, 1 << 19))
        with mock.patch.object(vulndb, "TOTAL_CAP", 3 << 20):
            for _ in range(3):  # check_db and entries_of each read every entry; the copy is still 2 MiB
                self.assertEqual(self.check(copy), [])
                self.assertEqual(vulns.entries_of(copy)[1], True)

    def test_only_the_indexes_are_cached(self):
        copy = self.copy(_bulky(2, 1 << 10))
        self.check(copy)
        vulns.entries_of(copy)
        self.assertEqual(sorted(copy.cache), sorted(vulndb.INDEX))


ENTRIES = 24  # 24 members of about MEMBER_CAP each: 96 MiB decompressed from a zip of a few hundred KiB


def bomb() -> bytes:
    """A zip in the database's layout whose every listed entry decompresses to just under MEMBER_CAP (whitespace
    around a well-formed entry), so no single member is refused."""
    ids = [f"GO-2099-{n:04d}" for n in range(ENTRIES)]
    body = io.BytesIO()
    with zipfile.ZipFile(body, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        z.writestr(vulndb.DB_JSON, json.dumps({"modified": "2026-11-12T00:00:00Z"}))
        z.writestr(vulndb.MODULES_JSON, json.dumps([{"path": "example.com/x", "vulns": [{"id": i} for i in ids]}]))
        z.writestr(vulndb.VULNS_JSON, json.dumps([{"id": i, "modified": "2026-11-12T00:00:00Z"} for i in ids]))
        for i in ids:
            entry = json.dumps({"id": i, "modified": "2026-11-12T00:00:00Z", "affected": []})
            z.writestr(f"ID/{i}.json", entry + " " * (vulndb.MEMBER_CAP - len(entry) - 1))
    return body.getvalue()


class EntriesReadUnderADecompressionBomb(unittest.TestCase):
    def test_entries_of_never_holds_every_member_in_memory_at_once(self):
        # vulns.entries_of reads members one at a time: a zip of members each at vulndb.MEMBER_CAP never sits in
        # memory at once. MEMBER_CAP bounds one member and FETCH_CAP the compressed zip, but nothing bounds their sum:
        # deflate packs 4 MiB of whitespace into about 4 KiB, so a 64 MiB zip can list some 16,000 such entries, tens
        # of GiB if held at once, and the row would die by the kernel's OOM kill with no named line. Here 24 entries:
        # the peak stays under four members, far below their sum (about 96 MiB).
        data = bomb()
        self.assertLess(len(data), 1 << 20)
        copy = vulns.VulndbCopy("/nonexistent", zip=zipfile.ZipFile(io.BytesIO(data)))
        tracemalloc.start()
        try:
            entries, complete = vulns.entries_of(copy)
            _, peak = tracemalloc.get_traced_memory()
        finally:
            tracemalloc.stop()
        self.assertEqual((len(entries), complete), (ENTRIES, True))
        self.assertLess(
            peak,
            4 * vulndb.MEMBER_CAP,
            f"{peak >> 20} MiB held at once for {ENTRIES} members of 4 MiB from a {len(data) >> 10} KiB zip",
        )


class VulnsRowOnHostileCopies(support.GateTest):
    scan = Scan.scan  # the row with gomods.load faked (support_rows_vulns' Scan), without re-running its cases

    def setUp(self) -> None:
        super().setUp()
        self.copy = os.path.join(self.root, "vulndb")
        os.makedirs(os.path.join(self.repo, "tools", "allowlists"))
        os.mkdir(self.copy)
        with open(os.path.join(self.repo, "tools", "deps-allowlist.json"), "w", encoding="utf-8") as f:
            f.write(listing(entry("example.com/dep")))
        with open(os.path.join(self.repo, vulns.WAIVERS), "w", encoding="utf-8") as f:
            json.dump({"schema": 1, "note": "the vulns row's exemptions", "rule": "vulns", "entries": []}, f)

    def install(self, body: bytes, fetched: str | None = None) -> None:
        """`body` as the copy, with a stamp that matches it (as make vulndb would write after its validation)."""
        with open(os.path.join(self.copy, "vulndb.zip"), "wb") as f:
            f.write(body)
        with open(os.path.join(self.copy, "stamp.json"), "w", encoding="utf-8") as f:
            json.dump(
                {
                    "fetched": fetched or stamp_time(NOW - timedelta(days=1)),
                    "sha256": hashlib.sha256(body).hexdigest(),
                    "url": vulndb.CANONICAL_URL,
                },
                f,
            )

    def test_a_member_whose_crc_fails_is_a_named_fault_not_a_crash(self):
        # A member whose CRC fails is a named fault, never a crash. Its bytes fail the zip's CRC (a bit flipped in
        # transit, or on disk before the stamp was written; make vulndb's validation reads only index/db.json), and
        # zipfile.BadZipFile out of check_db, open_copy or scan would end the row with a traceback instead of one
        # line per fault.
        dep = gomods.Module("example.com/dep", "v1.0.0", "", "", "", True)
        members = db_members(osv("GO-2099-0200", "example.com/dep", "1.0.1"))
        body = bytearray(zip_of(members, zipfile.ZIP_STORED))
        at = body.rfind(b'"GO-2099-0200", "modified"')  # inside ID/GO-2099-0200.json, the last member stored
        self.assertGreater(at, 0)
        body[at + 1] = ord("X")
        self.assertTrue(zipfile.is_zipfile(io.BytesIO(bytes(body))))  # still a zip; make vulndb accepts it
        self.install(bytes(body))
        try:
            faults, _ = self.scan(loaded(dep))
        except zipfile.BadZipFile as e:  # the crash
            self.fail(f"scan raised {type(e).__name__}: {e}")
        self.assertTrue(faults, "a corrupt member must be a named fault")

    def test_a_replacement_that_is_also_in_the_build_list_is_still_scanned(self):
        # A replaced module also in the build list is still scanned: `example.com/a => example.com/z v1.0.0` beside
        # example.com/z v1.5.0 in the same build list (go accepts it: checkMultiplePaths keys by path AND version,
        # cmd/go/internal/modload/load.go:2036) holds two versions of example.com/z. A scan keyed by path alone would
        # keep one, and z v1.0.0, which is built and vulnerable (fixed in 1.5.0), would never be matched.
        a = gomods.Module("example.com/a", "v1.0.0", "", "example.com/z", "v1.0.0", True)
        z = gomods.Module("example.com/z", "v1.5.0", "", "", "", True)
        self.install(zip_of(db_members(osv("GO-2099-0201", "example.com/z", "1.5.0"))))
        faults, _ = self.scan(loaded(a, z))
        self.assertIn("vulns: GO-2099-0201 example.com/z v1.0.0: fixed in 1.5.0", faults)

    def test_a_withdrawn_that_is_not_a_time_is_a_fault_not_a_skip(self):
        # A withdrawn value that is not a time is a fault, not a skip: `"withdrawn": true` (or "no", or 1) on an
        # entry that affects a built module must not drop it silently. OSV's withdrawn is an RFC 3339 time; x/vuln
        # decodes it into a *time.Time and refuses anything else. An entry the row cannot judge is a named fault,
        # never a skip.
        dep = gomods.Module("example.com/dep", "v1.0.0", "", "", "", True)
        self.install(zip_of(db_members(osv("GO-2099-0202", "example.com/dep", "1.0.1", withdrawn=True))))
        faults, _ = self.scan(loaded(dep))
        self.assertTrue(
            any("GO-2099-0202" in f for f in faults), f"the malformed entry vanished without a word: {faults}"
        )

    def test_the_copy_age_counts_utc_calendar_days_for_a_stamp_with_an_offset(self):
        # The copy's age counts UTC calendar days for a stamp with an offset. Fetched 2026-11-06T01:00:00+05:00 is
        # 2026-11-05T20:00Z, 8 UTC calendar days before NOW (2026-11-13), more than COPY_MAX_DAYS; the stamp's own
        # date, 2026-11-06, would give 7 days and a green row. The stamp's grammar accepts any offset (_RFC3339), so
        # the age is judged after astimezone(UTC).
        dep = gomods.Module("example.com/dep", "v1.0.0", "", "", "", True)
        body = zip_of(db_members(osv("GO-2099-0203", "example.com/other", "1.0.1"), modified="2026-11-04T00:00:00Z"))
        self.install(body, "2026-11-06T01:00:00+05:00")
        faults, _ = self.scan(loaded(dep))
        self.assertIn("vulns: the copy was fetched 8 days ago (2026-11-05), more than 7: run make vulndb", faults)
