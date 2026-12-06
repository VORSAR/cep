"""The rename ledger's checks 1 (ids), 2 (sidecar against the table) and 7 (scan paths), and the sidecar's `checked`
rule. Each test builds its own sidecar, table and maps; the last loads the committed sidecar and table."""

import contextlib
import copy
import faulthandler
import io
import json
import os
import signal
import subprocess
import sys
import tempfile
import unittest
from collections.abc import Sequence

from gate.bench import gorun, rename_map, renameledger

GO_MOD = "module github.com/vorsar/cep\n\ngo 1.27\n"
REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
HEADER = (
    "## The table\n\n"
    "| Id | Status | Disposition | Old → new | Rule | Reach (lanes) | Wave/lane | Couplings | Tests named after it |\n"
    "|---|---|---|---|---|---|---|---|---|\n"
)


def _ids() -> list[str]:
    """The table's ids as the ledger holds them, so a row added to the table moves one constant."""
    return list(renameledger.IDS)


def _row(rid: str) -> dict:
    return {
        "id": rid,
        "disposition": "rename",
        "parts": ["rename"],
        "wave": "W2",
        "lane": "L1",
        "entries": [
            {
                "lang": "go",
                "pkg": "github.com/vorsar/cep",
                "object": f"old{rid[1]}x{rid[3:]}",
                "to": "n" + rid[1] + "x" + rid[3:],
            }
        ],
        "files": [],
        "packages": [],
        "scan": [],
        "edits": [],
        "literals": [],
        "kept": [],
        "text": [],
        "checked": [],
        "forward": None,
        "reason": None,
    }


def _world() -> tuple[dict, dict[str, dict]]:
    rows = [_row(i) for i in _ids()]
    return {"schema": 1, "rows": rows}, {r["id"]: r for r in rows}


def _cell(row: dict) -> str:
    return "; ".join(f"`{e['object']}` → `{e['to']}`" for e in row["entries"])


def _table(sidecar: dict, disposition: dict[str, str] | None = None, old_new: dict[str, str] | None = None) -> str:
    lines = []
    for r in sidecar["rows"]:
        d = (disposition or {}).get(r["id"], r["disposition"])
        on = (old_new or {}).get(r["id"], _cell(r))
        lines.append(f"| {r['id']} | live | {d} | {on} | 1 | `.` | W2/L1 | none | none |\n")
    return "# t\n\n" + HEADER + "".join(lines) + "\n## Next\n"


def _golden_world(golden: str, dirs: Sequence[str] = (".",)) -> dict[str, str]:
    """A copy of tools/apipartition, a registry whose apidiff row's command names dirs, and api/exports.golden."""
    with open(os.path.join(REPO, "tools", "apipartition", "main.go"), encoding="utf-8") as f:
        apipartition = f.read()
    command = ["python3.15", "-I", "-B", "-X", "utf8", "gate/runner/rows/apidiff.py", *dirs]
    registry = {"schema": 1, "rows": [{"id": "lawdelta", "command": ["x"]}, {"id": "apidiff", "command": command}]}
    return {
        "tools/apipartition/main.go": apipartition,
        "gate/registry.json": json.dumps(registry),
        "api/exports.golden": golden,
    }


class Repo:
    """A git repository in its own temp dir; commits carry a fixed author, committer and date, and no global config."""

    def __init__(self, path: str) -> None:
        self.path = path
        self.env = {
            "PATH": os.environ["PATH"],
            "HOME": path,
            "GIT_CONFIG_NOSYSTEM": "1",
            "GIT_CONFIG_GLOBAL": os.devnull,
            "GIT_AUTHOR_NAME": "t",
            "GIT_AUTHOR_EMAIL": "t@example.invalid",
            "GIT_AUTHOR_DATE": "2026-01-01T00:00:00+0000",
            "GIT_COMMITTER_NAME": "t",
            "GIT_COMMITTER_EMAIL": "t@example.invalid",
            "GIT_COMMITTER_DATE": "2026-01-01T00:00:00+0000",
        }
        self.git("init", "-q", "-b", "main")

    def git(self, *args: str) -> str:
        r = gorun.run(["git", *args], cwd=self.path, env=self.env, timeout_s=60.0)
        if r.timed_out or r.exit != 0:
            raise AssertionError(f"git {' '.join(args)}: exit {r.exit}: {r.stderr}")
        return r.stdout

    def commit(self, subject: str, files: dict[str, str]) -> str:
        """Writes files (repo-relative path → text) and commits them; returns the commit's full hash."""
        for rel, text in files.items():
            path = os.path.join(self.path, rel)
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(path, "w", encoding="utf-8") as f:
                f.write(text)
        self.git("add", "-A")
        self.git("commit", "-q", "--allow-empty", "-m", subject)
        return self.git("rev-parse", "HEAD").strip()


def _fake_astequal(directory: str, lines: Sequence[str], code: int) -> str:
    """An executable standing in for the Go proof's binary: it appends its working directory and arguments to
    <directory>/calls.jsonl, prints lines and exits with code."""
    path, calls = os.path.join(directory, "astequal"), os.path.join(directory, "calls.jsonl")
    body = (
        f"#!{sys.executable} -IB\n"
        "import json, os, sys\n"
        f"with open({calls!r}, 'a', encoding='utf-8') as f:\n"
        "    f.write(json.dumps([os.getcwd(), sys.argv[1:]]) + '\\n')\n"
        f"for line in {list(lines)!r}:\n"
        "    print(line)\n"
        f"sys.exit({code})\n"
    )
    with open(path, "w", encoding="utf-8") as f:
        f.write(body)
    os.chmod(path, 0o755)
    return path


def _calls(astequal: str) -> list[list]:
    """The fake's calls, [working directory, arguments] each; none when it never ran."""
    path = os.path.join(os.path.dirname(astequal), "calls.jsonl")
    if not os.path.exists(path):
        return []
    with open(path, encoding="utf-8") as f:
        return [json.loads(line) for line in f]


def _ledger(repo: str, base: str, head: str, through: str, astequal: str | None = None) -> tuple[int, list[str]]:
    """main run with repo as the working directory; its exit code and its lines without the prefix. Without astequal,
    a fake whose projection agrees (exit 0, no lines). main installs its own SIGTERM handler; the test's is restored."""
    out = io.StringIO()
    previous = signal.getsignal(signal.SIGTERM)
    try:
        with tempfile.TemporaryDirectory() as fakes, contextlib.chdir(repo), contextlib.redirect_stdout(out):
            binary = astequal or _fake_astequal(fakes, [], 0)
            code = renameledger.main([base, head, "--through", through, "--astequal", binary])
    finally:
        signal.signal(signal.SIGTERM, previous)
    return code, [line.removeprefix(renameledger.PREFIX) for line in out.getvalue().splitlines()]


def _check(sidecar: dict, table_text: str, maps: dict[str, dict] | None = None) -> list[str]:
    table = renameledger.parse_table(table_text)
    return renameledger.sidecar_findings(renameledger.parse_sidecar(json.dumps(sidecar)), table, maps or {})


class Checks(unittest.TestCase):
    def test_complete_sidecar_table_and_maps_exit_0(self) -> None:
        sidecar, by = _world()
        by["G5-3"]["scan"] = ["gate/nets.json"]
        e = by["G5-3"]["entries"][0]
        maps = {
            "docs/sprints/s1-1c-12-renames/g5-3.json": {
                "schema": 1,
                "commit": "c",
                "go": [{k: e[k] for k in ("pkg", "object", "to")}],
                "scan": ["gate/nets.json"],
            }
        }
        self.assertEqual(_check(sidecar, _table(sidecar), maps), [])

    def test_missing_id_is_named(self) -> None:
        sidecar, _ = _world()
        table = _table(sidecar)
        sidecar["rows"] = [r for r in sidecar["rows"] if r["id"] != "G6-41"]
        self.assertIn("id G6-41 missing", _check(sidecar, table))

    def test_doubled_id_is_named(self) -> None:
        sidecar, by = _world()
        table = _table(sidecar)
        sidecar["rows"].append(copy.deepcopy(by["G5-7"]))
        self.assertIn("id G5-7 doubled", _check(sidecar, table))

    def test_unknown_disposition_is_named(self) -> None:
        sidecar, by = _world()
        by["G5-9"]["disposition"] = "moved"
        self.assertIn('id G5-9: disposition "moved" unknown', _check(sidecar, _table(sidecar, {"G5-9": "rename"})))

    def test_rejected_without_reason_is_named(self) -> None:
        sidecar, by = _world()
        by["G5-12"].update(disposition="rejected", parts=["rejected"], entries=[])
        self.assertIn(
            "id G5-12: rejected without a reason", _check(sidecar, _table(sidecar, old_new={"G5-12": "no change"}))
        )

    def test_forwarded_part_without_destination_is_named(self) -> None:
        sidecar, by = _world()
        by["G5-20"].update(disposition="split", parts=["rename", "forwarded"], reason="the rest needs behaviour")
        table = _table(sidecar, {"G5-20": "split (rename + forwarded) → S1.1c-15"})
        self.assertIn("id G5-20: forwarded part without a destination", _check(sidecar, table))

    def test_table_name_not_in_sidecar_is_named(self) -> None:
        sidecar, by = _world()
        cell = _cell(by["G5-30"]) + "; field `T.f` → `extraName`"
        self.assertIn(
            "table G5-30: extraName not in the sidecar", _check(sidecar, _table(sidecar, old_new={"G5-30": cell}))
        )

    def test_sidecar_name_not_in_table_is_named(self) -> None:
        sidecar, by = _world()
        table = _table(sidecar)
        by["G5-31"]["entries"].append({"lang": "py", "module": "gate.x", "object": "f#a", "to": "count"})
        self.assertIn("sidecar G5-31: count not in the table", _check(sidecar, table))

    def test_table_disposition_differs_from_sidecar_is_named(self) -> None:
        sidecar, by = _world()
        by["G5-40"].update(disposition="split", parts=["rename", "forwarded"], forward="S1.1c-15", reason="r")
        self.assertIn(
            "table G5-40: disposition rejected but the sidecar says split (rename + forwarded)",
            _check(sidecar, _table(sidecar, {"G5-40": "rejected"})),
        )

    def test_table_disposition_matches_sidecar_passes(self) -> None:
        sidecar, by = _world()
        by["G5-40"].update(disposition="split", parts=["rename", "forwarded"], forward="S1.1c-15", reason="r")
        by["G5-41"].update(disposition="split", parts=["file", "forwarded"], forward="S1.1c-15", reason="r", entries=[])
        by["G5-42"].update(disposition="split", parts=["rename", "rejected"], reason="r")
        by["G5-43"].update(disposition="forwarded", parts=["forwarded"], forward="S1.1c-13", reason="r", entries=[])
        cells = {
            "G5-40": "split: rename; forwarded to S1.1c-15 — the docstring",
            "G5-41": "split: file (K4p) `a.py` → `b.py`; **forwarded** to S1.1c-15 — the rest",
            "G5-42": "split: rename the class; **rejected** — `main.main`'s `deps`",
            "G5-43": "forwarded → S1.1c-13",
        }
        names = {"G5-41": "file `a.py` → `b.py`", "G5-43": "no change"}
        by["G5-41"]["files"] = [{"from": "a.py", "to": "b.py"}]
        self.assertEqual(_check(sidecar, _table(sidecar, cells, names)), [])

    def test_map_scan_not_the_rows_coupling_is_named(self) -> None:
        sidecar, by = _world()
        by["G5-50"]["scan"] = ["gate/nets.json"]
        e = by["G5-50"]["entries"][0]
        m = {"schema": 1, "commit": "c", "go": [{k: e[k] for k in ("pkg", "object", "to")}], "scan": ["gate/law.json"]}
        out = _check(sidecar, _table(sidecar), {"docs/sprints/s1-1c-12-renames/m.json": m})
        self.assertIn("map docs/sprints/s1-1c-12-renames/m.json: scan gate/law.json is not the row's coupling", out)
        self.assertIn("sidecar G5-50: coupling gate/nets.json missing from the map's scan", out)

    def test_map_scan_equal_to_coupling_passes(self) -> None:
        sidecar, by = _world()
        by["G5-50"]["scan"] = ["gate/nets.json"]
        by["G5-51"]["scan"] = ["api/exports.golden", "gate/nets.json"]
        g = [{k: by[i]["entries"][0][k] for k in ("pkg", "object", "to")} for i in ("G5-50", "G5-51")]
        m = {"schema": 1, "commit": "c", "go": g, "scan": ["api/exports.golden", "gate/nets.json"]}
        self.assertEqual(_check(sidecar, _table(sidecar), {"docs/sprints/s1-1c-12-renames/m.json": m}), [])

    def test_sidecar_checked_not_a_document_is_named(self) -> None:
        sidecar, by = _world()
        by["G5-60"]["checked"] = ["gate/nets.json"]
        self.assertIn("sidecar G5-60: checked gate/nets.json is not a document", _check(sidecar, _table(sidecar)))

    def test_sidecar_checked_document_passes(self) -> None:
        sidecar, by = _world()
        by["G5-60"]["checked"] = ["README.md", "docs/sprints/s1-1c-12-renames.json", "docs/reviews/plants/x.json"]
        self.assertEqual(_check(sidecar, _table(sidecar)), [])


class Adapter(unittest.TestCase):
    def test_unreadable_sidecar_exits_2(self) -> None:
        with self.assertRaises(renameledger.Unreadable):
            renameledger.parse_sidecar('{"schema": 2, "rows": []}')
        with self.assertRaises(renameledger.Unreadable):
            renameledger.parse_sidecar("{")

    def test_sidecar_row_missing_key_is_unreadable(self) -> None:
        sidecar, by = _world()
        del by["G5-3"]["kept"]
        with self.assertRaises(renameledger.Unreadable) as cm:
            renameledger.parse_sidecar(json.dumps(sidecar))
        self.assertEqual(str(cm.exception), 'sidecar: row G5-3: missing "kept"')

    def test_sidecar_row_unknown_key_is_unreadable(self) -> None:
        sidecar, by = _world()
        by["G5-4"]["note"] = "x"
        with self.assertRaises(renameledger.Unreadable) as cm:
            renameledger.parse_sidecar(json.dumps(sidecar))
        self.assertEqual(str(cm.exception), 'sidecar: row G5-4: unknown key "note"')

    def test_sidecar_row_list_key_not_a_list_is_unreadable(self) -> None:
        sidecar, by = _world()
        by["G5-5"]["entries"] = None
        with self.assertRaises(renameledger.Unreadable) as cm:
            renameledger.parse_sidecar(json.dumps(sidecar))
        self.assertEqual(str(cm.exception), 'sidecar: row G5-5: "entries" is not a list')

    def test_table_without_its_section_is_unreadable(self) -> None:
        with self.assertRaises(renameledger.Unreadable):
            renameledger.parse_table("# no table here\n")

    def test_main_on_a_missing_revision_exits_2(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            Repo(tmp)
            code, out = _ledger(tmp, "no-such-rev", "HEAD", "W1")
        self.assertEqual(code, 2)
        self.assertTrue(out[0].startswith("error: git show"), out)

    def test_main_internal_error_exits_2_not_1(self) -> None:
        out = io.StringIO()
        with contextlib.redirect_stdout(out), self.assertRaises(SystemExit) as cm:
            renameledger.main(["a", "b", "--through", "W4"])
        self.assertEqual(cm.exception.code, 2)
        self.assertTrue(out.getvalue().startswith("renameledger: error: internal error: ArgumentError"), out.getvalue())

    def test_astequal_is_required(self) -> None:
        out = io.StringIO()
        with contextlib.redirect_stdout(out), self.assertRaises(SystemExit) as cm:
            renameledger.main(["a", "b", "--through", "W1"])
        self.assertEqual(cm.exception.code, 2)
        want = "renameledger: error: internal error: ArgumentError: the following arguments are required: --astequal"
        self.assertEqual(out.getvalue(), want + "\n")

    def test_repo_is_the_working_directory(self) -> None:
        # Git runs in the working directory, never in the script's own tree. This repo's HEAD sidecar lacks
        # G6-41, which the script tree's HEAD has: the finding is the witness that the working directory was read.
        sidecar, _ = _world()
        table = _table(sidecar)
        sidecar["rows"] = [r for r in sidecar["rows"] if r["id"] != "G6-41"]
        with tempfile.TemporaryDirectory() as tmp:
            repo = Repo(tmp)
            sidecar_files = {renameledger.SIDECAR: json.dumps(sidecar), renameledger.TABLE: table}
            repo.commit("base", {"go.mod": GO_MOD, **sidecar_files, **_golden_world("")})
            code, out = _ledger(tmp, "HEAD", "HEAD", "W1")
        self.assertEqual((code, out), (1, ["id G6-41 missing", "table G6-41 not in the sidecar"]))


MAPS = "docs/sprints/s1-1c-12-renames/"


def _git_world(w1: tuple[str, ...] = ()) -> tuple[dict, dict[str, dict]]:
    """The world with every row in W3 except the ids in w1: --through W1 or W2 expects maps for w1's rows only."""
    sidecar, by = _world()
    for r in sidecar["rows"]:
        r["wave"] = "W1" if r["id"] in w1 else "W3"
    return sidecar, by


def _map_of(commit: str, *rows: dict) -> str:
    go = [{k: e[k] for k in ("pkg", "object", "to")} for r in rows for e in r["entries"]]
    return json.dumps({"schema": 1, "commit": commit, "go": go})


def _base(repo: Repo, sidecar: dict, files: dict[str, str] | None = None) -> str:
    """The base commit: go.mod (check 5 runs `go list ./...` at base and head), the sidecar, the table, the golden's
    world (check 4 runs apipartition at head) and files."""
    sidecar_files = {renameledger.SIDECAR: json.dumps(sidecar), renameledger.TABLE: _table(sidecar)}
    return repo.commit("base", {"go.mod": GO_MOD, **sidecar_files, **_golden_world(""), **(files or {})})


GO_181 = '{"lang":"go","object":"old5x181","pkg":"github.com/vorsar/cep","to":"n5x181"}'
GO_182 = '{"lang":"go","object":"old5x182","pkg":"github.com/vorsar/cep","to":"n5x182"}'


class Maps(unittest.TestCase):
    """Check 3: the maps added in base..head against the sidecar's rows up to --through."""

    def test_rows_through_the_wave_with_their_maps_pass(self) -> None:
        sidecar, by = _git_world(("G5-181", "G5-182"))
        with tempfile.TemporaryDirectory() as tmp:
            repo = Repo(tmp)
            base = _base(repo, sidecar)
            repo.commit("rename a", {MAPS + "TG-1.json": _map_of("rename a", by["G5-181"])})
            repo.commit("rename b", {MAPS + "TG-2.json": _map_of("rename b", by["G5-182"])})
            self.assertEqual(_ledger(tmp, base, "HEAD", "W1"), (0, []))

    def test_map_entry_not_in_sidecar_is_named(self) -> None:
        sidecar, by = _git_world(("G5-181",))
        wrong = copy.deepcopy(by["G5-181"])
        wrong["entries"][0]["to"] = "wrong"
        with tempfile.TemporaryDirectory() as tmp:
            repo = Repo(tmp)
            base = _base(repo, sidecar)
            repo.commit("rename a", {MAPS + "TG-1.json": _map_of("rename a", wrong)})
            code, out = _ledger(tmp, base, "HEAD", "W1")
        self.assertEqual(
            (code, out),
            (
                1,
                [
                    "map docs/sprints/s1-1c-12-renames/TG-1.json:"
                    ' {"object":"old5x181","pkg":"github.com/vorsar/cep","to":"wrong"} is not in the sidecar',
                    f"sidecar G5-181: {GO_181} has no map",
                ],
            ),
        )

    def test_sidecar_entry_without_map_is_named(self) -> None:
        sidecar, by = _git_world(("G5-181", "G5-182"))
        with tempfile.TemporaryDirectory() as tmp:
            repo = Repo(tmp)
            base = _base(repo, sidecar)
            repo.commit("rename a", {MAPS + "TG-1.json": _map_of("rename a", by["G5-181"])})
            self.assertEqual(_ledger(tmp, base, "HEAD", "W1"), (1, [f"sidecar G5-182: {GO_182} has no map"]))

    def test_map_commit_not_the_subject_is_named(self) -> None:
        sidecar, by = _git_world(("G5-181",))
        with tempfile.TemporaryDirectory() as tmp:
            repo = Repo(tmp)
            base = _base(repo, sidecar)
            sha = repo.commit("rename G5-181", {MAPS + "TG-1.json": _map_of("rename it", by["G5-181"])})
            code, out = _ledger(tmp, base, "HEAD", "W1")
        self.assertEqual(
            (code, out),
            (1, [f'map docs/sprints/s1-1c-12-renames/TG-1.json: commit "rename it" is not the subject of {sha[:12]}']),
        )

    def test_invalid_map_exits_2_naming_it(self) -> None:
        # Strict map reading: every map goes through rename_map.load_map; a map without `commit` is refused.
        sidecar, by = _git_world(("G5-181",))
        go = [{k: e[k] for k in ("pkg", "object", "to")} for e in by["G5-181"]["entries"]]
        with tempfile.TemporaryDirectory() as tmp:
            repo = Repo(tmp)
            base = _base(repo, sidecar)
            repo.commit("rename a", {MAPS + "TG-1.json": json.dumps({"schema": 1, "go": go})})
            code, out = _ledger(tmp, base, "HEAD", "W1")
        self.assertEqual(
            (code, out),
            (2, ["error: map docs/sprints/s1-1c-12-renames/TG-1.json: commit must be one non-empty line"]),
        )

    def test_not_a_map_name_is_named(self) -> None:
        sidecar, by = _git_world(("G5-181",))
        with tempfile.TemporaryDirectory() as tmp:
            repo = Repo(tmp)
            base = _base(repo, sidecar)
            repo.commit("rename a", {MAPS + "TG-01.json": _map_of("rename a", by["G5-181"])})
            code, out = _ledger(tmp, base, "HEAD", "W1")
        self.assertEqual(
            (code, out),
            (
                1,
                [
                    "map docs/sprints/s1-1c-12-renames/TG-01.json: not a map name",
                    f"sidecar G5-181: {GO_181} has no map",
                ],
            ),
        )


class MapsOnTheBase(unittest.TestCase):
    """Check 3 for a later wave's PR: its base already holds the earlier waves' maps, each proven in its own PR; they
    cover their rows, and each is still held to the sidecar."""

    def _world(self) -> tuple[dict, dict]:
        sidecar, by = _git_world(("G5-181",))
        by["G5-182"]["wave"] = "W2"
        return sidecar, by

    def test_a_map_on_the_base_covers_its_row(self) -> None:
        sidecar, by = self._world()
        with tempfile.TemporaryDirectory() as tmp:
            repo = Repo(tmp)
            repo.commit("start", {"go.mod": GO_MOD})
            repo.commit("rename a", {MAPS + "TG-1.json": _map_of("rename a", by["G5-181"])})
            base = _base(repo, sidecar)
            repo.commit("rename b", {MAPS + "L1-1.json": _map_of("rename b", by["G5-182"])})
            self.assertEqual(_ledger(tmp, base, "HEAD", "W2"), (0, []))

    def test_a_map_on_the_base_not_in_the_sidecar_is_named(self) -> None:
        sidecar, by = self._world()
        wrong = copy.deepcopy(by["G5-181"])
        wrong["entries"][0]["to"] = "wrong"
        with tempfile.TemporaryDirectory() as tmp:
            repo = Repo(tmp)
            repo.commit("start", {"go.mod": GO_MOD})
            repo.commit("rename a", {MAPS + "TG-1.json": _map_of("rename a", wrong)})
            base = _base(repo, sidecar)
            repo.commit("rename b", {MAPS + "L1-1.json": _map_of("rename b", by["G5-182"])})
            code, out = _ledger(tmp, base, "HEAD", "W2")
        self.assertEqual(
            (code, out),
            (
                1,
                [
                    "map docs/sprints/s1-1c-12-renames/TG-1.json:"
                    ' {"object":"old5x181","pkg":"github.com/vorsar/cep","to":"wrong"} is not in the sidecar',
                    f"sidecar G5-181: {GO_181} has no map",
                ],
            ),
        )


def _named(sha: str, subject: str) -> str:
    return f'commit {sha[:12]} "{subject}": no map and not a docs or marker commit'


LITERAL = {"file": "a/a.go", "line": 3, "from": "old5x181", "to": "n5x181"}
TEXT = {"file": "a/testdata/out.txt", "test": "TestOut", "flag": "-update", "why": "regenerated"}


class MapsEditBytes(unittest.TestCase):
    """Check 3 holds every entry that edits bytes, `literals` and `text` too, to the reviewed sidecar, so an
    unreviewed literal or regenerated file never gets past the ledger."""

    def _check(self, row_extra: dict, map_extra: dict) -> list[str]:
        row = _row("G5-181")
        row["wave"] = "W1"
        row.update(row_extra)
        m = {"schema": 1, "commit": "rename a", "go": [{k: row["entries"][0][k] for k in ("pkg", "object", "to")}]}
        m.update(map_extra)
        return renameledger.check_maps(
            [row], {MAPS + "TG-1.json": m}, {MAPS + "TG-1.json": ("a" * 40, "rename a")}, "W1"
        )

    def test_map_literal_not_in_sidecar_is_named(self) -> None:
        self.assertEqual(
            self._check({}, {"literals": [LITERAL]}),
            [
                "map docs/sprints/s1-1c-12-renames/TG-1.json:"
                ' {"file":"a/a.go","from":"old5x181","line":3,"to":"n5x181"} is not in the sidecar'
            ],
        )

    def test_sidecar_literal_without_map_is_named(self) -> None:
        self.assertEqual(
            self._check({"literals": [LITERAL]}, {}),
            ['sidecar G5-181: {"file":"a/a.go","from":"old5x181","line":3,"to":"n5x181"} has no map'],
        )

    def test_map_text_not_in_sidecar_is_named(self) -> None:
        self.assertEqual(
            self._check({}, {"text": [TEXT]}),
            [
                "map docs/sprints/s1-1c-12-renames/TG-1.json:"
                ' {"file":"a/testdata/out.txt","flag":"-update","test":"TestOut","why":"regenerated"}'
                " is not in the sidecar"
            ],
        )

    def test_sidecar_text_without_map_is_named(self) -> None:
        self.assertEqual(
            self._check({"text": [TEXT]}, {}),
            [
                "sidecar G5-181:"
                ' {"file":"a/testdata/out.txt","flag":"-update","test":"TestOut","why":"regenerated"} has no map'
            ],
        )

    def test_literal_and_text_in_both_pass(self) -> None:
        self.assertEqual(
            self._check({"literals": [LITERAL], "text": [TEXT]}, {"literals": [LITERAL], "text": [TEXT]}), []
        )

    def test_a_literal_in_another_row_does_not_stand_for_this_one(self) -> None:
        row = _row("G5-181")
        row["wave"] = "W1"
        other = _row("G5-182")
        other["wave"] = "W1"
        other["literals"] = [LITERAL]
        m = {"schema": 1, "commit": "rename a", "go": [{k: row["entries"][0][k] for k in ("pkg", "object", "to")}]}
        found = renameledger.check_maps(
            [row, other], {MAPS + "TG-1.json": m}, {MAPS + "TG-1.json": ("a" * 40, "rename a")}, "W1"
        )
        self.assertIn('sidecar G5-182: {"file":"a/a.go","from":"old5x181","line":3,"to":"n5x181"} has no map', found)


class Commits(unittest.TestCase):
    """Check 6: each commit in base..head adds exactly one map, or is docs only, or is the marker. Each passing kind is
    walked beside a tool commit, whose finding is the witness that the walk reached the range."""

    def _walk(self, files: dict[str, str]) -> tuple[str, str, tuple[int, list[str]]]:
        """base, then a commit of the kind under test (files), then a tool commit; walked --through W2."""
        sidecar, _ = _git_world()
        with tempfile.TemporaryDirectory() as tmp:
            repo = Repo(tmp)
            base = _base(repo, sidecar)
            kind = repo.commit("the kind", files)
            tool = repo.commit("tool", {"gate/x.py": "x = 1\n"})
            return kind, tool, _ledger(tmp, base, "HEAD", "W2")

    def test_commit_without_map_outside_closed_list_is_named(self) -> None:
        kind, tool, got = self._walk({"gate/y.py": "y = 1\n"})
        self.assertEqual(got, (1, [_named(kind, "the kind"), _named(tool, "tool")]))

    def test_docs_only_commit_passes(self) -> None:
        _, tool, got = self._walk({"README.md": "r\n", "docs/a.md": "a\n"})
        self.assertEqual(got, (1, [_named(tool, "tool")]))

    def test_marker_commit_passes(self) -> None:
        _, tool, got = self._walk({"gate/current-sprint": "S\n", "gate/sprints.json": "{}\n"})
        self.assertEqual(got, (1, [_named(tool, "tool")]))

    def test_sidecar_with_table_edit_passes(self) -> None:
        sidecar, _ = _git_world()
        files = {renameledger.SIDECAR: json.dumps(sidecar, indent=1), renameledger.TABLE: _table(sidecar) + "\n"}
        _, tool, got = self._walk(files)
        self.assertEqual(got, (1, [_named(tool, "tool")]))

    def test_sidecar_alone_is_named(self) -> None:
        # The sidecar is docs only beside a table edit; alone, it is not.
        sidecar, _ = _git_world()
        kind, tool, got = self._walk({renameledger.SIDECAR: json.dumps(sidecar, indent=1)})
        self.assertEqual(got, (1, [_named(kind, "the kind"), _named(tool, "tool")]))

    def test_through_the_first_wave_only_map_commits_are_walked(self) -> None:
        sidecar, by = _git_world(("G5-181", "G5-182"))
        with tempfile.TemporaryDirectory() as tmp:
            repo = Repo(tmp)
            base = _base(repo, sidecar)
            tool = repo.commit("tool", {"gate/x.py": "x = 1\n"})
            two = repo.commit(
                "rename both",
                {
                    MAPS + "TG-1.json": _map_of("rename both", by["G5-181"]),
                    MAPS + "TG-2.json": _map_of("rename both", by["G5-182"]),
                },
            )
            w1, w2 = _ledger(tmp, base, "HEAD", "W1"), _ledger(tmp, base, "HEAD", "W2")
        both = f'commit {two[:12]} "rename both": adds 2 maps'
        self.assertEqual(w1, (1, [both]))
        self.assertEqual(w2, (1, [_named(tool, "tool"), both]))


MODULE = "github.com/vorsar/cep"


def _paths(*rel: str) -> list[str]:
    """The import paths of the module's root and of each repo-relative directory in rel."""
    return [MODULE, *(f"{MODULE}/{r}" for r in rel)]


def _changed(*rel: str) -> list[str]:
    return [f"import path {MODULE}/{r} changed and the sidecar does not name it" for r in rel]


class ImportPaths(unittest.TestCase):
    """Check 5: the public import paths differ exactly by the sidecar's packages moves."""

    def test_unlisted_import_path_change_is_named(self) -> None:
        got = renameledger.check_import_paths(_paths("io", "foo"), _paths("io", "bar"), [], MODULE)
        self.assertEqual(got, _changed("bar", "foo"))

    def test_subpackage_move_derived_from_prefix_passes(self) -> None:
        before, after = (
            _paths("io", "io/inmemory", "io/inmemory/x"),
            _paths("cepio", "cepio/inmemory", "cepio/inmemory/x"),
        )
        # The witness that the comparison sees the move: without the sidecar's pair, all six paths are named.
        self.assertEqual(
            renameledger.check_import_paths(before, after, [], MODULE),
            _changed("cepio", "cepio/inmemory", "cepio/inmemory/x", "io", "io/inmemory", "io/inmemory/x"),
        )
        self.assertEqual(renameledger.check_import_paths(before, after, [("io", "cepio")], MODULE), [])

    def test_subpackage_move_not_under_prefix_is_named(self) -> None:
        # iox merely starts with io's letters: the pair io -> cepio does not move it.
        got = renameledger.check_import_paths(_paths("io", "iox"), _paths("cepio", "cepiox"), [("io", "cepio")], MODULE)
        self.assertEqual(got, _changed("cepiox", "iox"))

    def test_internal_and_tools_paths_ignored(self) -> None:
        before = _paths("internal/a", "tools/b", "gate/c", "internalx")
        after = _paths("internal/z", "tools/y", "gate/d")
        # internalx is public (not under internal/): its removal is the witness that the comparison ran.
        self.assertEqual(renameledger.check_import_paths(before, after, [], MODULE), _changed("internalx"))

    def test_move_from_not_at_base_is_named(self) -> None:
        moves = [("G5-100", "iox", "cepiox"), ("G5-101", "io", "cepio"), ("G5-102", "internal/a", "internal/b")]
        got = renameledger.check_move_sources(moves, _paths("io", "internal/a"), MODULE, "abc123")
        self.assertEqual(got, ["sidecar G5-100: package iox is not at abc123"])

    def test_package_moves_of_rows_through_the_wave(self) -> None:
        sidecar, by = _world()
        by["G5-10"].update(wave="W2", packages=[{"from": "io", "to": "cepio"}])
        by["G5-11"].update(wave="W3", packages=[{"from": "x", "to": "y"}])
        rows = renameledger.parse_sidecar(json.dumps(sidecar))
        self.assertEqual(renameledger.package_moves(rows, "W2"), [("G5-10", "io", "cepio")])
        self.assertEqual(renameledger.package_moves(rows, "W3"), [("G5-10", "io", "cepio"), ("G5-11", "x", "y")])


GO_LIST_CEILING_S = 300  # two throwaway worktrees and two `go list ./...` runs per ledger run


class ImportPathsListed(unittest.TestCase):
    """Check 5 inside the ledger's run: `go list ./...` at base and head, each in a throwaway worktree."""

    def setUp(self) -> None:
        faulthandler.dump_traceback_later(GO_LIST_CEILING_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)

    def _move_io(self, packages: list[dict[str, str]]) -> tuple[int, list[str]]:
        """io/a.go at base becomes cepio/a.go at head in one commit adding G5-181's map; G5-181 (W1) carries
        packages, and its map carries G5-181's go entry and packages, so check 3 holds."""
        sidecar, by = _git_world(("G5-181",))
        by["G5-181"]["packages"] = packages
        go = [{k: e[k] for k in ("pkg", "object", "to")} for e in by["G5-181"]["entries"]]
        move = {"schema": 1, "commit": "move io", "go": go, "packages": packages}
        with tempfile.TemporaryDirectory() as tmp:
            repo = Repo(tmp)
            base = _base(repo, sidecar, {"io/a.go": "package io\n"})
            repo.git("rm", "-q", "io/a.go")
            repo.commit("move io", {"cepio/a.go": "package cepio\n", MAPS + "TG-1.json": json.dumps(move)})
            return _ledger(tmp, base, "HEAD", "W1")

    def test_package_move_named_by_the_sidecar_passes(self) -> None:
        # The witness first: without the sidecar's pair, both import paths are named.
        self.assertEqual(self._move_io([]), (1, _changed("cepio", "io")))
        self.assertEqual(self._move_io([{"from": "io", "to": "cepio"}]), (0, []))

    def test_go_list_failure_exits_2(self) -> None:
        # base lists io; head adds a file whose import block does not parse (go list reads only a file's package
        # clause and imports), so go list fails there and the line names HEAD.
        sidecar, _ = _git_world()
        with tempfile.TemporaryDirectory() as tmp:
            repo = Repo(tmp)
            base = _base(repo, sidecar, {"io/a.go": "package io\n"})
            repo.commit("broken", {"io/b.go": "package io\n\nimport (\n"})
            code, out = _ledger(tmp, base, "HEAD", "W1")
        self.assertEqual(code, 2, out)
        self.assertEqual(len(out), 1, out)
        self.assertTrue(out[0].startswith("error: go list ./... at HEAD: exit 1: "), out)
        self.assertIn("b.go", out[0])


GOLDEN_CEILING_S = 300  # two throwaway worktrees, two `go list ./...` runs and one `go run` per ledger run
PUBLIC = "package cep\n\nfunc Open() {}\n\nfunc Close() {}\n"
# What apipartition writes for PUBLIC, by its header's rule: one `<package> <ident> <kind> <signature>` line per
# exported declaration, sorted.
PUBLIC_GOLDEN = "cep Close func func Close()\ncep Open func func Open()\n"


class ProjectedGolden(unittest.TestCase):
    """Check 4: the Go proof's projection of the base golden through the sidecar equals the head golden, and the head
    golden is what apipartition --write writes at head."""

    def setUp(self) -> None:
        faulthandler.dump_traceback_later(GOLDEN_CEILING_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)

    def _project(self, lines: Sequence[str], code: int, golden: str = "") -> tuple[int, list[str], list[list], str]:
        """The ledger over a base and one map commit (G5-181, W1), with a fake astequal printing lines and exiting
        with code, and a head golden over PUBLIC; the exit, the lines, the fake's calls and the argv it should have
        had, its working directory first (the repo's real path)."""
        sidecar, by = _git_world(("G5-181",))
        with tempfile.TemporaryDirectory() as tmp, tempfile.TemporaryDirectory() as fakes:
            repo = Repo(tmp)
            base = _base(repo, sidecar, {"cep.go": PUBLIC, **_golden_world(golden or PUBLIC_GOLDEN)})
            repo.commit("rename a", {MAPS + "TG-1.json": _map_of("rename a", by["G5-181"])})
            astequal = _fake_astequal(fakes, lines, code)
            code, out = _ledger(tmp, base, "HEAD", "W1", astequal)
            argv = ["-project-golden", "docs/sprints/s1-1c-12-renames.json", base, "HEAD", "--through", "W1"]
            want = [os.path.realpath(tmp), argv]
            return code, out, _calls(astequal), want

    def test_projected_golden_same_spelled_other_object_passes(self) -> None:
        # The fake stands for a projection that renamed one object and left a same-spelled other alone: exit 0. The
        # witness that check 4 had its chance: the proof ran once, in the repo, on the sidecar, base and head.
        code, out, calls, want = self._project([], 0)
        self.assertEqual((code, out), (0, []))
        self.assertEqual([[os.path.realpath(cwd), argv] for cwd, argv in calls], [want])

    def test_through_is_passed_to_the_projection(self) -> None:
        # The projection reads only the rows whose wave is at most the ledger's --through: the fake's argv carries it.
        code, out, calls, _ = self._project([], 0)
        self.assertEqual((code, out), (0, []))
        self.assertEqual([argv[-2:] for _, argv in calls], [["--through", "W1"]])

    def test_projected_golden_missing_entry_is_named(self) -> None:
        line = "astequal: golden: entry missing cep Renamed func func Renamed()"
        code, out, _, _ = self._project([line], 1)
        self.assertEqual((code, out), (1, ["golden: entry missing cep Renamed func func Renamed()"]))

    def test_planted_extra_golden_entry_is_named(self) -> None:
        lines = ["astequal: golden: entry extra cep Planted func func Planted()", "astequal: golden: entry extra cep Z"]
        code, out, _, _ = self._project(lines, 1)
        self.assertEqual(
            (code, out), (1, ["golden: entry extra cep Planted func func Planted()", "golden: entry extra cep Z"])
        )

    def _projection(self, lines: Sequence[str]) -> list[str]:
        """projected_golden alone, over a fake astequal printing lines and exiting 1."""
        with tempfile.TemporaryDirectory() as repo, tempfile.TemporaryDirectory() as fakes:
            return renameledger.projected_golden(repo, _fake_astequal(fakes, lines, 1), "base", "head", "W1")

    def test_multiline_golden_entry_is_one_finding(self) -> None:
        # A golden entry spans lines (a struct's fields, then its brace); the proof prints the continuation lines
        # without its prefix. The entry after it opens a finding of its own.
        lines = [
            "astequal: golden: entry missing cep App type type App struct {",
            "\tName string",
            "}",
            "astequal: golden: entry extra cep Z func func Z()",
        ]
        self.assertEqual(
            self._projection(lines),
            [
                "golden: entry missing cep App type type App struct {\n\tName string\n}",
                "golden: entry extra cep Z func func Z()",
            ],
        )

    def test_continuation_without_entry_exits_2(self) -> None:
        with self.assertRaises(renameledger.Unreadable) as cm:
            self._projection(["\tName string", "astequal: golden: entry missing cep Z func func Z()"])
        self.assertEqual(str(cm.exception), "astequal -project-golden: exit 1: \tName string")

    def test_projection_refused_exits_2(self) -> None:
        code, out, _, _ = self._project(["astequal: refused: the sidecar does not type-check"], 2)
        self.assertEqual(
            (code, out),
            (2, ["error: astequal -project-golden: exit 2: astequal: refused: the sidecar does not type-check"]),
        )

    def test_golden_not_regenerated_is_named(self) -> None:
        # The committed golden lacks Close's entry; the projection (the fake) agrees with it, apipartition does not.
        code, out, _, _ = self._project([], 0, golden="cep Open func func Open()\n")
        self.assertEqual((code, out), (1, ["golden: not what apipartition --write writes"]))

    def test_golden_regenerated_passes(self) -> None:
        # The witness first: the same world with Close's entry dropped from the golden is named; whole, it passes.
        dropped = self._project([], 0, golden="cep Open func func Open()\n")[:2]
        self.assertEqual(dropped, (1, ["golden: not what apipartition --write writes"]))
        self.assertEqual(self._project([], 0, golden=PUBLIC_GOLDEN)[:2], (0, []))


class Stop(unittest.TestCase):
    """A SIGTERM to the ledger stops the child it is running, then the ledger exits 2 naming the stop."""

    def setUp(self) -> None:
        faulthandler.dump_traceback_later(GOLDEN_CEILING_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)

    def test_term_stops_the_projection_and_exits_2(self) -> None:
        sidecar, by = _git_world(("G5-181",))
        with tempfile.TemporaryDirectory() as tmp, tempfile.TemporaryDirectory() as fakes:
            repo = Repo(tmp)
            base = _base(repo, sidecar)
            repo.commit("rename a", {MAPS + "TG-1.json": _map_of("rename a", by["G5-181"])})
            # The fake proof writes its pid into a FIFO (the test's read waits for it, no polling), then waits for a
            # signal for ever.
            ready, fake = os.path.join(fakes, "ready"), os.path.join(fakes, "astequal")
            os.mkfifo(ready)
            with open(fake, "w", encoding="utf-8") as f:
                f.write(
                    f"#!{sys.executable} -IB\nimport os, signal\nwith open({ready!r}, 'w') as f:\n"
                    "    f.write(str(os.getpid()))\nwhile True:\n    signal.pause()\n"
                )
            os.chmod(fake, 0o755)
            script = os.path.join(REPO, "gate", "bench", "renameledger.py")
            argv = [sys.executable, "-I", "-B", script, base, "HEAD", "--through", "W1", "--astequal", fake]
            log = os.path.join(fakes, "ledger.log")
            with open(log, "wb") as out:
                proc = subprocess.Popen(
                    argv, cwd=tmp, stdin=subprocess.DEVNULL, stdout=out, stderr=out, start_new_session=True
                )
            fake_pid = 0
            try:
                with open(ready, encoding="utf-8") as f:  # the state waited for: the fake proof is running
                    fake_pid = int(f.read())
                proc.send_signal(signal.SIGTERM)
                code = proc.wait(timeout=60)
                # Its own session, gone with the ledger's stop. A live one, this user's own, takes the signal and
                # raises nothing; EPERM is macOS's answer for a group with only a zombie, or one ps still holds.
                with self.assertRaises((ProcessLookupError, PermissionError)):
                    os.killpg(fake_pid, 0)
            finally:
                for pgid in (proc.pid, fake_pid):
                    with contextlib.suppress(ProcessLookupError, PermissionError):  # EPERM: as above, none left
                        if pgid:
                            os.killpg(pgid, signal.SIGKILL)
                proc.wait()
            with open(log, encoding="utf-8") as f:
                text = f.read()
        self.assertEqual(code, 2, text)
        self.assertEqual(text, "renameledger: error: internal error: Terminated: stopped by SIGTERM\n")


class Committed(unittest.TestCase):
    def test_committed_sidecar_and_table_pass_checks_1_and_2(self) -> None:
        with open(os.path.join(REPO, renameledger.SIDECAR), encoding="utf-8") as f:
            sidecar = renameledger.parse_sidecar(f.read())
        with open(os.path.join(REPO, renameledger.TABLE), encoding="utf-8") as f:
            table = renameledger.parse_table(f.read())
        self.assertEqual((len(sidecar), len(table)), (233, 233))
        self.assertEqual(renameledger.sidecar_findings(sidecar, table, {}), [])
        # The witness that the comparison ran on the real rows: one part dropped from G5-7's record is named.
        planted = copy.deepcopy(sidecar)
        g57 = next(r for r in planted if r["id"] == "G5-7")
        g57["parts"] = ["rename", "forwarded"]
        self.assertEqual(
            renameledger.sidecar_findings(planted, table, {}),
            [
                "table G5-7: disposition split (rename + rejected + forwarded)"
                " but the sidecar says split (rename + forwarded)"
            ],
        )

    def test_every_committed_row_loads_as_a_map(self) -> None:
        # A row the proofs' loader refuses stops its lane only when it makes the map; loading every row here keeps the
        # sidecar's entries in the schema, so a row that does not load is named, never passed over in silence.
        with open(os.path.join(REPO, renameledger.SIDECAR), encoding="utf-8") as f:
            sidecar = renameledger.parse_sidecar(f.read())
        renaming = [row for row in sidecar if row["entries"] or row["files"] or row["packages"]]
        self.assertEqual(len(renaming), 219)
        self.assertEqual({row["id"]: refusal for row in renaming if (refusal := _load_refusal(row))}, {})
        # The witness: one kept entry without its index is named.
        planted = copy.deepcopy(next(row for row in renaming if row["id"] == "G5-109"))
        del next(k for k in planted["kept"] if "line" in k)["index"]
        self.assertRegex(_load_refusal(planted), r'kept\[\d+\]: missing "index"')


def _load_refusal(row: dict) -> str:
    """The loader's refusal of the map a row gives, "" when it loads."""
    entries: dict[str, list[dict]] = {"go": [], "py": []}
    for entry in row["entries"]:
        entries[entry["lang"]].append({key: value for key, value in entry.items() if key != "lang"})
    lists = ("files", "packages", "literals", "edits", "kept", "scan", "text", "checked")
    content = {**entries, **{name: row[name] for name in lists}}
    written = {"schema": 1, "commit": "row", **{name: values for name, values in content.items() if values}}
    try:
        rename_map.load_map(MAPS + "L1-1.json", json.dumps(written).encode())
    except rename_map.MapError as refusal:
        return str(refusal)
    return ""


if __name__ == "__main__":
    unittest.main()
