"""The rename ledger's checks 1 (ids), 2 (sidecar against the table) and 7 (scan paths), and the sidecar's `checked`
rule (S1.1c-12 design note v4 §5). Each test builds its own sidecar, table and maps; the last loads the committed
sidecar and table."""

import contextlib
import copy
import io
import json
import os
import tempfile
import unittest

from gate.bench import renameledger

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
HEADER = (
    "## The table\n\n"
    "| Id | Status | Disposition | Old → new | Rule | Reach (lanes) | Wave/lane | Couplings | Tests named after it |\n"
    "|---|---|---|---|---|---|---|---|---|\n"
)


def _ids() -> list[str]:
    return [f"G5-{n}" for n in range(1, 190)] + [f"G6-{n}" for n in range(1, 42)]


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


def _check(sidecar: dict, table_text: str, maps: dict[str, dict] | None = None) -> list[str]:
    table = renameledger.parse_table(table_text)
    return renameledger.check(renameledger.parse_sidecar(json.dumps(sidecar)), table, maps or {})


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

    def test_table_without_its_section_is_unreadable(self) -> None:
        with self.assertRaises(renameledger.Unreadable):
            renameledger.parse_table("# no table here\n")

    def test_main_on_a_missing_revision_exits_2(self) -> None:
        out = io.StringIO()
        with tempfile.TemporaryDirectory() as tmp, contextlib.redirect_stdout(out):
            code = renameledger.main(["no-such-rev", "HEAD", "--through", "W1"], repo=tmp)
        self.assertEqual(code, 2)
        self.assertTrue(out.getvalue().startswith("renameledger: error: git show"), out.getvalue())

    def test_main_internal_error_exits_2_not_1(self) -> None:
        out = io.StringIO()
        with contextlib.redirect_stdout(out), self.assertRaises(SystemExit) as cm:
            renameledger.main(["a", "b", "--through", "W4"], repo=REPO)
        self.assertEqual(cm.exception.code, 2)
        self.assertTrue(out.getvalue().startswith("renameledger: error: internal error: ArgumentError"), out.getvalue())

    def test_default_tree_is_the_scripts_own(self) -> None:
        self.assertEqual(renameledger.ROOT, REPO)


class Committed(unittest.TestCase):
    def test_committed_sidecar_and_table_pass_checks_1_and_2(self) -> None:
        with open(os.path.join(REPO, renameledger.SIDECAR), encoding="utf-8") as f:
            sidecar = renameledger.parse_sidecar(f.read())
        with open(os.path.join(REPO, renameledger.TABLE), encoding="utf-8") as f:
            table = renameledger.parse_table(f.read())
        self.assertEqual((len(sidecar), len(table)), (230, 230))
        self.assertEqual(renameledger.check(sidecar, table, {}), [])
        # The witness that the comparison ran on the real rows: one part dropped from G5-7's record is named.
        planted = copy.deepcopy(sidecar)
        g57 = next(r for r in planted if r["id"] == "G5-7")
        g57["parts"] = ["rename", "forwarded"]
        self.assertEqual(
            renameledger.check(planted, table, {}),
            [
                "table G5-7: disposition split (rename + rejected + forwarded)"
                " but the sidecar says split (rename + forwarded)"
            ],
        )


if __name__ == "__main__":
    unittest.main()
