"""The rename ledger: the sidecar, the table and the maps agree (S1.1c-12 design note v4 §5).

    python3.15 -I -B <tree>/gate/bench/renameledger.py <base> <head> --through <W1|W2|W3>

Checks 1 (ids), 2 (the sidecar against the table) and 7 (scan paths), and the sidecar's `checked` rule (documents
only). The sidecar and the table are read at <head>; the maps are those added in <base>..<head> under
docs/sprints/s1-1c-12-renames/. Exit 0 all hold; 1 findings, one line each; 2 an unreadable sidecar, table or map, or a
git failure. Checks 3 to 6 are not built yet; this file runs none of them.
"""

import argparse
import json
import os
import re
import signal
import sys
from collections.abc import Mapping, Sequence

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))

from gate.bench import gorun

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
SIDECAR = "docs/sprints/s1-1c-12-renames.json"
TABLE = "docs/sprints/s1-1c-12-renames.md"
MAPS = "docs/sprints/s1-1c-12-renames/"
PREFIX = "renameledger: "
GIT_TIMEOUT_S = 60.0

IDS = tuple([f"G5-{n}" for n in range(1, 190)] + [f"G6-{n}" for n in range(1, 42)])
DISPOSITIONS = frozenset({"rename", "split", "file", "package", "unexport", "rejected", "forwarded", "gone"})
PARTS = frozenset({"rename", "split", "file", "package", "unexport", "forwarded", "rejected"})
# The table's words for a part, read from the Disposition cell.
PART_WORDS = {
    "rename": "rename",
    "renamed": "rename",
    "split": "split",
    "file": "file",
    "package": "package",
    "unexport": "unexport",
    "forward": "forwarded",
    "forwarded": "forwarded",
    "reject": "rejected",
    "rejected": "rejected",
}
COLUMNS = ("Id", "Status", "Disposition", "Old → new", "Rule", "Reach (lanes)", "Wave/lane", "Couplings")
DOC_DIRS = ("docs/sprints/", "docs/reviews/")


class Unreadable(Exception):
    """An input the ledger cannot read: exit 2."""


def parse_sidecar(text: str) -> list[dict]:
    """The sidecar's rows; schema 1 with a `rows` list of objects, each with a string `id`."""
    try:
        doc = json.loads(text)
    except ValueError as e:
        raise Unreadable(f"sidecar: not JSON: {e}") from e
    if not isinstance(doc, dict) or doc.get("schema") != 1 or not isinstance(doc.get("rows"), list):
        raise Unreadable('sidecar: not {"schema": 1, "rows": [...]}')
    for row in doc["rows"]:
        if not isinstance(row, dict) or not isinstance(row.get("id"), str):
            raise Unreadable("sidecar: a row is not an object with a string id")
    return doc["rows"]


def _cells(line: str) -> list[str]:
    body = line.strip()
    if not (body.startswith("|") and body.endswith("|")):
        return []
    return [c.strip() for c in re.split(r"(?<!\\)\|", body[1:-1])]


def parse_table(text: str) -> list[dict[str, str]]:
    """The rows of section "## The table": id, disposition, old_new and wave_lane, in table order."""
    lines = text.splitlines()
    try:
        start = lines.index("## The table")
    except ValueError as e:
        raise Unreadable('table: no section "## The table"') from e
    rows: list[dict[str, str]] = []
    header = None
    for line in lines[start + 1 :]:
        if line.startswith("## "):
            break
        cells = _cells(line)
        if not cells:
            continue
        if header is None:
            if tuple(cells[: len(COLUMNS)]) != COLUMNS:
                raise Unreadable(f"table: header is not {' | '.join(COLUMNS)} | …")
            header = cells
            continue
        if all(set(c) <= {"-", ":"} for c in cells):
            continue
        if len(cells) != len(header):
            raise Unreadable(f"table: row {cells[0]!r} has {len(cells)} cells, not {len(header)}")
        rows.append({"id": cells[0], "disposition": cells[2], "old_new": cells[3], "wave_lane": cells[6]})
    if header is None:
        raise Unreadable("table: no header row")
    return rows


def _parts_fit(d: str, parts: list) -> bool:
    if not all(isinstance(p, str) and p in PARTS for p in parts) or len(set(parts)) != len(parts):
        return False
    if d == "gone":
        return parts == []
    if d == "split":
        return parts == ["split"] or len(parts) >= 2
    return parts == [d]


def _check_ids(rows: Sequence[dict]) -> list[str]:
    out = []
    seen: dict[str, int] = {}
    for row in rows:
        seen[row["id"]] = seen.get(row["id"], 0) + 1
    for rid in IDS:
        if rid not in seen:
            out.append(f"id {rid} missing")
        elif seen[rid] > 1:
            out.append(f"id {rid} doubled")
    out.extend(f"id {rid}: not one of G5-1..G5-189, G6-1..G6-41" for rid in sorted(set(seen) - set(IDS)))
    for row in rows:
        rid, d, parts = row["id"], row.get("disposition"), row.get("parts")
        if d not in DISPOSITIONS:
            out.append(f'id {rid}: disposition "{d}" unknown')
            continue
        if not isinstance(parts, list) or not _parts_fit(d, parts):
            out.append(f'id {rid}: parts {json.dumps(parts)} do not fit disposition "{d}"')
            continue
        reason = row.get("reason")
        if (d == "rejected" or "rejected" in parts) and not reason:
            out.append(f"id {rid}: rejected without a reason")
        if d == "gone" and not reason:
            out.append(f"id {rid}: gone without a reason")
        if "forwarded" in parts:
            if not row.get("forward"):
                out.append(f"id {rid}: forwarded part without a destination")
            if not reason:
                out.append(f"id {rid}: forwarded part without a reason")
    return out


def _top_level_split(text: str, seps: str) -> list[str]:
    """text split at each separator outside parentheses and backticks."""
    out, depth, tick, cur = [], 0, False, []
    for ch in text:
        if ch == "`":
            tick = not tick
        elif not tick and ch == "(":
            depth += 1
        elif not tick and ch == ")":
            depth = max(0, depth - 1)
        elif not tick and depth == 0 and ch in seps:
            out.append("".join(cur))
            cur = []
            continue
        cur.append(ch)
    out.append("".join(cur))
    return out


def table_disposition(cell: str) -> tuple[str | None, list[str] | None]:
    """The cell's disposition (its leading word; None when not in the closed set) and the parts it names (None when it
    names none: a bare `split`). `split (<a> + <b>)` names a and b; `split: <a>; <b> …` (or `+`) names each segment's
    leading word, up to the first ` — `. Any other leading word w names the one part w (`gone`: none)."""
    m = re.match(r"\**([a-z]+)\**", cell)
    word = m.group(1) if m else ""
    if word not in DISPOSITIONS:
        return None, None
    if word == "gone":
        return word, []
    if word != "split":
        return word, [word]
    rest = cell[m.end() :]
    if rest.startswith(" ("):
        close = rest.find(")")
        segments = rest[2:close].split("+") if close > 0 else []
    elif rest.startswith(":"):
        head = rest[1:].split(" — ", 1)[0]
        segments = [s for part in _top_level_split(head, ";") for s in _top_level_split(part, "+")]
    else:
        return word, None
    parts = []
    for seg in segments:
        w = re.match(r"\s*\**([a-z]+)\**", seg)
        parts.append(PART_WORDS.get(w.group(1), w.group(1)) if w else seg.strip())
    return word, parts


def _show(d: object, parts: Sequence[str] | None) -> str:
    if not parts or list(parts) == [d]:
        return str(d)
    return f"{d} ({' + '.join(parts)})"


_NEW_NAME = re.compile(r"→\s*`([^`]+)`")


def _word_in(name: str, text: str) -> bool:
    return re.search(r"(?<![A-Za-z0-9_])" + re.escape(name) + r"(?![A-Za-z0-9_])", text) is not None


def _check_table(rows: Sequence[dict], table: Sequence[Mapping[str, str]]) -> list[str]:
    out = []
    by_id: dict[str, list[Mapping[str, str]]] = {}
    for t in table:
        by_id.setdefault(t["id"], []).append(t)
    sidecar_ids = {r["id"] for r in rows}
    for tid in sorted(by_id):
        if len(by_id[tid]) > 1:
            out.append(f"table {tid} doubled")
        if tid not in sidecar_ids:
            out.append(f"table {tid} not in the sidecar")
    for row in rows:
        rid = row["id"]
        if rid not in by_id:
            out.append(f"table {rid} missing")
            continue
        t = by_id[rid][0]
        d, parts = table_disposition(t["disposition"])
        s_d, s_parts = row.get("disposition"), row.get("parts") or []
        if d is None:
            out.append(f'table {rid}: disposition "{t["disposition"]}" not a known word')
        elif d != s_d or (parts is not None and sorted(parts) != sorted(s_parts)):
            out.append(f"table {rid}: disposition {_show(d, parts)} but the sidecar says {_show(s_d, s_parts)}")
        tos = []
        for e in row.get("entries") or []:
            to = e.get("to") if isinstance(e, dict) else None
            if isinstance(to, str):
                tos.append(to)
                if not _word_in(to, t["old_new"]):
                    out.append(f"sidecar {rid}: {to} not in the table")
        paths = [e.get("to") for kind in ("files", "packages") for e in row.get(kind) or [] if isinstance(e, dict)]
        for name in _NEW_NAME.findall(t["old_new"]):
            if _PATH.fullmatch(name) and ("/" in name or name.endswith((".go", ".py"))):
                if not any(isinstance(p, str) and _path_names(name.rstrip("/"), p) for p in paths):
                    out.append(f"table {rid}: {name} not in the sidecar")
            elif _IDENT.fullmatch(name) and re.split(r"[.#]", name)[-1] not in tos:
                out.append(f"table {rid}: {name} not in the sidecar")
    return out


# A backticked span after an arrow is a new name when it is a repo path (it holds a `/` or ends .go or .py: `a/b.go`,
# `b.go`, `cepio/`; compared with the row's files' and packages' `to`) or an identifier path (`Name`, `Type.member`,
# `f#local`; its last element compared with the entries' `to`); anything else (read-aloud code such as
# `pr.PendingTimers()`) is not a name.
_IDENT = re.compile(r"[A-Za-z_][A-Za-z0-9_]*(?:[.#][A-Za-z_][A-Za-z0-9_]*)*")
_PATH = re.compile(r"[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*/?")


def _path_names(name: str, to: str) -> bool:
    """name is to, or to's tail at a path boundary (the table writes `router_intake.go` for a file beside its old)."""
    return to == name or to.endswith("/" + name)


def _keys(row: Mapping) -> set[str]:
    """A sidecar row's or a map's go, py, files, packages and edits entries as comparable keys."""
    keys = set()
    go = [e for e in row.get("entries") or [] if e.get("lang") != "py"] + list(row.get("go") or [])
    py = [e for e in row.get("entries") or [] if e.get("lang") == "py"] + list(row.get("py") or [])
    keys.update(json.dumps(["go", e.get("pkg"), e.get("object"), e.get("to")]) for e in go)
    keys.update(json.dumps(["py", e.get("module"), e.get("object"), e.get("to")]) for e in py)
    for kind in ("files", "packages", "edits"):
        keys.update(json.dumps([kind, e], sort_keys=True) for e in row.get(kind) or [])
    return keys


def _check_scan(rows: Sequence[dict], maps: Mapping[str, Mapping]) -> list[str]:
    """A map's rows are the sidecar rows sharing at least one go, py, files, packages or edits entry with it."""
    out = []
    for path in sorted(maps):
        m = maps[path]
        mkeys = _keys(m)
        want: dict[str, list[str]] = {}
        for r in rows:
            if _keys(r) & mkeys:
                for p in r.get("scan") or []:
                    want.setdefault(p, []).append(r["id"])
        have = set(m.get("scan") or [])
        out.extend(f"map {path}: scan {p} is not the row's coupling" for p in sorted(have - set(want)))
        for p in sorted(set(want) - have):
            out.extend(f"sidecar {rid}: coupling {p} missing from the map's scan" for rid in want[p])
    return out


def _check_checked(rows: Sequence[dict]) -> list[str]:
    out = []
    for row in rows:
        for p in row.get("checked") or []:
            if not (isinstance(p, str) and (p.endswith(".md") or p.startswith(DOC_DIRS))):
                out.append(f"sidecar {row['id']}: checked {p} is not a document")
    return out


def check(rows: Sequence[dict], table: Sequence[Mapping[str, str]], maps: Mapping[str, Mapping]) -> list[str]:
    """Checks 1, 2 and 7 and the `checked` rule; the findings, one line each."""
    return _check_ids(rows) + _check_table(rows, table) + _check_checked(rows) + _check_scan(rows, maps)


def _git(repo: str, *args: str) -> str:
    r = gorun.run(["git", "-C", repo, *args], cwd=repo, timeout_s=GIT_TIMEOUT_S)
    if r.timed_out or r.exit != 0:
        raise Unreadable(f"git {' '.join(args)}: exit {r.exit}: {r.stderr.strip()}")
    return r.stdout


def run(repo: str, base: str, head: str) -> list[str]:
    rows = parse_sidecar(_git(repo, "show", f"{head}:{SIDECAR}"))
    table = parse_table(_git(repo, "show", f"{head}:{TABLE}"))
    added = _git(repo, "diff", "--name-only", "--no-renames", "--diff-filter=A", base, head, "--", MAPS)
    maps = {}
    for path in sorted(p for p in added.splitlines() if p.endswith(".json")):
        try:
            m = json.loads(_git(repo, "show", f"{head}:{path}"))
        except ValueError as e:
            raise Unreadable(f"map {path}: not JSON: {e}") from e
        if not isinstance(m, dict) or m.get("schema") != 1:
            raise Unreadable(f"map {path}: not a schema 1 object")
        maps[path] = m
    return check(rows, table, maps)


def main(argv: Sequence[str], repo: str | None = None) -> int:
    signal.signal(signal.SIGCHLD, signal.SIG_DFL)
    try:
        ap = argparse.ArgumentParser(prog="renameledger.py", exit_on_error=False)
        ap.add_argument("base")
        ap.add_argument("head")
        ap.add_argument("--through", required=True, choices=("W1", "W2", "W3"))
        args = ap.parse_args(list(argv))
        findings = run(repo or ROOT, args.base, args.head)
    except Unreadable as e:
        print(f"{PREFIX}error: {e}", flush=True)
        return 2
    except BaseException as e:  # every other failure, a stop included, is exit 2 with its reason, never exit 1
        print(f"{PREFIX}error: internal error: {type(e).__name__}: {e}", flush=True)
        raise SystemExit(2) from e
    for line in findings:
        print(PREFIX + line)
    sys.stdout.flush()
    return 1 if findings else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
