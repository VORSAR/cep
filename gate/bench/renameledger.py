"""The rename ledger: the sidecar, the table and the maps agree (S1.1c-12 design note v4 §5).

    python3.15 -I -B <proof-worktree>/gate/bench/renameledger.py <base> <head> --through <W1|W2|W3> \
        --astequal <proof-bin>

run with the repository under test as the working directory (DA-10); <proof-bin> is the Go proof's binary built at
the proof worktree (§3.1: the proof tools run from PR 1's tip).

Checks 1 (ids), 2 (the sidecar against the table), 3 (the maps against the sidecar), 5 (the import paths), 4 (the
projected golden), 6 (every commit) and 7 (scan paths), and the sidecar's `checked` rule (documents only). The sidecar
and the table are read at <head>; the maps are those added in <base>..<head> under docs/sprints/s1-1c-12-renames/,
each read through rename_map.load_map. Check 5 runs `go list ./...` at <base> and at <head>, each in a throwaway
worktree, against the `packages` moves of the rows whose wave is at most --through. Check 4 runs `<proof-bin>
-project-golden <sidecar> <base> <head> --through <W>` in the working directory (each `golden: …` line, with the
unprefixed lines after it, is one finding), then `go run ./tools/apipartition --write` over the apidiff row's package
directories in a throwaway worktree at <head>: its bytes must be api/exports.golden's there. Exit 0 all hold; 1
findings, one each (a golden entry's finding spans its lines); 2 an unreadable sidecar, table or
map (a map load_map refuses), a git or worktree failure, a `go list`, projection or apipartition that failed or was
killed by the wall clock. A SIGTERM stops every child process before the exit.
"""

import argparse
import json
import os
import re
import signal
import sys
import tempfile
from collections.abc import Mapping, Sequence

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))

from gate import term
from gate.bench import gorun, mutate, rename_map
from gate.runner import env

SIDECAR = "docs/sprints/s1-1c-12-renames.json"
TABLE = "docs/sprints/s1-1c-12-renames.md"
MAPS = "docs/sprints/s1-1c-12-renames/"
PREFIX = "renameledger: "
# A map's name under MAPS (design note §1.1).
MAP_NAME = re.compile(r"(TG|TP|L[1-6]|X)-[1-9][0-9]*\.json")
WAVES = ("W1", "W2", "W3")
MARKER = frozenset({"gate/current-sprint", "gate/sprints.json"})
GIT_TIMEOUT_S = 60.0
GO_LIST_TIMEOUT_S = 300.0  # `go list ./...` parses every package; it builds nothing
PROJECTION_TIMEOUT_S = 600.0  # the Go proof lists and type-checks <base> and reads both goldens
APIPARTITION_TIMEOUT_S = 300.0  # `go run` builds one stdlib-only command and parses the public packages
EXPORTS_GOLDEN = "api/exports.golden"
REGISTRY = "gate/registry.json"
APIDIFF_SCRIPT = "gate/runner/rows/apidiff.py"  # the apidiff row's command: its arguments are the package dirs
PROOF_PREFIX = "astequal: "
GO_MODULE_PATH = "github.com/vorsar/cep"

IDS = tuple([f"G5-{n}" for n in range(1, 193)] + [f"G6-{n}" for n in range(1, 42)])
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
# Every sidecar row has exactly these keys; the LIST_KEYS hold lists.
ROW_KEYS = (
    "id",
    "disposition",
    "parts",
    "wave",
    "lane",
    "entries",
    "files",
    "packages",
    "scan",
    "edits",
    "literals",
    "kept",
    "text",
    "forward",
    "reason",
    "checked",
)
# Check 3 compares these map lists with the sidecar: the objects and paths renamed, and every entry that edits bytes
# (a literal or law-file edit, a regenerated file), so none gets past the reviewed table (break-it G-E1, G-E2).
MAP_ENTRY_KINDS = ("go", "py", "files", "packages", "edits", "literals", "text")
LIST_KEYS = ("parts", "entries", "files", "packages", "scan", "edits", "literals", "kept", "text", "checked")
COLUMNS = ("Id", "Status", "Disposition", "Old → new", "Rule", "Reach (lanes)", "Wave/lane", "Couplings")
DOC_DIRS = ("docs/sprints/", "docs/reviews/")
# Check 5: the module's directories whose packages are not public import paths.
PRIVATE_DIRS = ("internal", "tools", "gate")


class Unreadable(Exception):
    """An input the ledger cannot read: exit 2."""


def parse_sidecar(text: str) -> list[dict]:
    """The sidecar's rows; schema 1 with a `rows` list of objects, each with a string `id`, exactly ROW_KEYS, and a list
    under each of LIST_KEYS."""
    try:
        doc = json.loads(text)
    except ValueError as e:
        raise Unreadable(f"sidecar: not JSON: {e}") from e
    if not isinstance(doc, dict) or doc.get("schema") != 1 or not isinstance(doc.get("rows"), list):
        raise Unreadable('sidecar: not {"schema": 1, "rows": [...]}')
    for row in doc["rows"]:
        if not isinstance(row, dict) or not isinstance(row.get("id"), str):
            raise Unreadable("sidecar: a row is not an object with a string id")
        missing, unknown = sorted(set(ROW_KEYS) - set(row)), sorted(set(row) - set(ROW_KEYS))
        if missing:
            raise Unreadable(f'sidecar: row {row["id"]}: missing "{missing[0]}"')
        if unknown:
            raise Unreadable(f'sidecar: row {row["id"]}: unknown key "{unknown[0]}"')
        for k in LIST_KEYS:
            if not isinstance(row[k], list):
                raise Unreadable(f'sidecar: row {row["id"]}: "{k}" is not a list')
    return doc["rows"]


def _table_cells(line: str) -> list[str]:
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
        cells = _table_cells(line)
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
    out.extend(f"id {rid}: not one of G5-1..G5-192, G6-1..G6-41" for rid in sorted(set(seen) - set(IDS)))
    for row in rows:
        rid, d, parts = row["id"], row["disposition"], row["parts"]
        if d not in DISPOSITIONS:
            out.append(f'id {rid}: disposition "{d}" unknown')
            continue
        if not _parts_fit(d, parts):
            out.append(f'id {rid}: parts {json.dumps(parts)} do not fit disposition "{d}"')
            continue
        reason = row["reason"]
        if (d == "rejected" or "rejected" in parts) and not reason:
            out.append(f"id {rid}: rejected without a reason")
        if d == "gone" and not reason:
            out.append(f"id {rid}: gone without a reason")
        if "forwarded" in parts:
            if not row["forward"]:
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


def _show_disposition(d: object, parts: Sequence[str] | None) -> str:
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
        s_d, s_parts = row["disposition"], row["parts"]
        if d is None:
            out.append(f'table {rid}: disposition "{t["disposition"]}" not a known word')
        elif d != s_d or (parts is not None and sorted(parts) != sorted(s_parts)):
            shown, sidecar_shown = _show_disposition(d, parts), _show_disposition(s_d, s_parts)
            out.append(f"table {rid}: disposition {shown} but the sidecar says {sidecar_shown}")
        tos = []
        for e in row["entries"]:
            to = e.get("to") if isinstance(e, dict) else None
            if isinstance(to, str):
                tos.append(to)
                if not _word_in(to, t["old_new"]):
                    out.append(f"sidecar {rid}: {to} not in the table")
        paths = [e.get("to") for kind in ("files", "packages") for e in row[kind] if isinstance(e, dict)]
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


def _entry_key(kind: object, e: object) -> str:
    """go and py entries compare by lang, pkg or module, object and to; every other kind's entries whole."""
    if kind in ("go", "py") and isinstance(e, dict):
        return json.dumps([kind, e.get("module" if kind == "py" else "pkg"), e.get("object"), e.get("to")])
    return json.dumps([kind, e], sort_keys=True)


def _row_entries(row: Mapping) -> list[tuple[object, object]]:
    """A sidecar row's `entries` (kind: the entry's lang) and its files, packages and every entry that edits bytes
    (edits, literals, text), as (kind, entry)."""
    out: list[tuple[object, object]] = [(e.get("lang") if isinstance(e, dict) else None, e) for e in row["entries"]]
    return out + [(kind, e) for kind in MAP_ENTRY_KINDS[2:] for e in row[kind]]


def _map_entries(m: Mapping) -> list[tuple[object, object]]:
    """A map's go, py, files, packages, edits, literals and text entries (each key optional, default []), as (kind,
    entry)."""
    return [(kind, e) for kind in MAP_ENTRY_KINDS for e in m.get(kind, [])]


def _entry_keys(entries: Sequence[tuple[object, object]]) -> set[str]:
    return {_entry_key(kind, e) for kind, e in entries}


def _show_entry(e: object) -> str:
    return json.dumps(e, sort_keys=True, ensure_ascii=False, separators=(",", ":"))


def _is_map(path: str) -> bool:
    return path.startswith(MAPS) and MAP_NAME.fullmatch(path[len(MAPS) :]) is not None


def check_maps(
    rows: Sequence[dict],
    maps: Mapping[str, Mapping],
    added: Mapping[str, tuple[str, str]],
    through: str,
    on_base: Mapping[str, Mapping] | None = None,
) -> list[str]:
    """Check 3. added: every path added under MAPS in base..head → (hash, subject) of the commit that added it; maps:
    the loaded maps among them (those with a map's name); on_base: the maps the base already holds, each added and
    proven in an earlier wave's PR. The union of all those maps' go, py, files, packages, edits, literals and text
    equals the sidecar's for the rows whose wave is at most through; each map's entries are the sidecar's, and each
    added map's commit is its commit's subject (a map on the base had its subject checked in its own PR)."""
    waves = WAVES[: WAVES.index(through) + 1]
    expected: dict[str, tuple[str, object]] = {}
    for r in rows:
        if r["wave"] in waves:
            for kind, e in _row_entries(r):
                expected.setdefault(_entry_key(kind, e), (r["id"], e))
    out, have = [], set()
    for path in sorted(on_base or {}):
        for kind, e in _map_entries(on_base[path]):
            key = _entry_key(kind, e)
            have.add(key)
            if key not in expected:
                out.append(f"map {path}: {_show_entry(e)} is not in the sidecar")
    for path in sorted(added):
        if path not in maps:
            out.append(f"map {path}: not a map name")
            continue
        sha, subject = added[path]
        m = maps[path]
        if m.get("commit") != subject:
            out.append(f'map {path}: commit "{m.get("commit")}" is not the subject of {sha[:12]}')
        for kind, e in _map_entries(m):
            key = _entry_key(kind, e)
            have.add(key)
            if key not in expected:
                out.append(f"map {path}: {_show_entry(e)} is not in the sidecar")
    for key, (rid, e) in expected.items():
        if key not in have:
            out.append(f"sidecar {rid}: {_show_entry(e)} has no map")
    return out


def check_commits(commits: Sequence[tuple[str, str, Sequence[tuple[str, str]]]], through: str) -> list[str]:
    """Check 6. commits: base..head oldest first, each (hash, subject, its (status, path) changes). Each adds exactly
    one map, or is docs only (every path ends .md, or is the sidecar beside the table), or is the marker (only
    gate/current-sprint and gate/sprints.json; an empty or merge commit is neither). Through W1 only the commits that
    add a map are walked."""
    out = []
    for sha, subject, changes in commits:
        paths = {p for _, p in changes}
        n = sum(1 for status, p in changes if status == "A" and _is_map(p))
        if n == 1 or (n == 0 and through == "W1"):
            continue
        if n > 1:
            out.append(f'commit {sha[:12]} "{subject}": adds {n} maps')
            continue
        docs = all(p.endswith(".md") or (p == SIDECAR and TABLE in paths) for p in paths)
        if not paths or not (docs or paths <= MARKER):
            out.append(f'commit {sha[:12]} "{subject}": no map and not a docs or marker commit')
    return out


def package_moves(rows: Sequence[dict], through: str) -> list[tuple[str, str, str]]:
    """The (id, from, to) of each `packages` pair of the rows whose wave is at most through, in row order; from and to
    are repo-relative directories (`{"from": "io", "to": "cepio"}`)."""
    waves = WAVES[: WAVES.index(through) + 1]
    moves = []
    for r in rows:
        if r["wave"] not in waves:
            continue
        for e in r["packages"]:
            if not (isinstance(e, dict) and isinstance(e.get("from"), str) and isinstance(e.get("to"), str)):
                raise Unreadable(f"sidecar: row {r['id']}: a packages entry is not {{from, to}}")
            moves.append((r["id"], e["from"], e["to"]))
    return moves


def _is_under(path: str, directory: str) -> bool:
    """path is directory or inside it, at a path boundary: github.com/vorsar/cep/iox is not under .../io."""
    return path == directory or path.startswith(directory + "/")


def _public_import_paths(paths: Sequence[str], module: str) -> set[str]:
    """The module's import paths minus those under <module>/internal, <module>/tools and <module>/gate."""
    hidden = [f"{module}/{d}" for d in PRIVATE_DIRS]
    return {p for p in paths if _is_under(p, module) and not any(_is_under(p, h) for h in hidden)}


def _moved_import_path(path: str, moves: Sequence[tuple[str, str]], module: str) -> str:
    """path after the longest move whose from it is under (`io` -> `cepio` moves .../io/inmemory to
    .../cepio/inmemory); path itself when none is."""
    best = None
    for src, dst in moves:
        anchor = f"{module}/{src}"
        if _is_under(path, anchor) and (best is None or len(anchor) > len(best[0])):
            best = (anchor, f"{module}/{dst}")
    return path if best is None else best[1] + path[len(best[0]) :]


def check_import_paths(
    before: Sequence[str], after: Sequence[str], moves: Sequence[tuple[str, str]], module: str
) -> list[str]:
    """Check 5. before and after: `go list ./...` import paths at the two revisions; moves: the sidecar's approved
    packages pairs (repo-relative from, to). The public paths at before, each moved by its pair, must be the public
    paths at after; each path removed or added that no pair explains is named once, sorted."""
    public_before, public_after = _public_import_paths(before, module), _public_import_paths(after, module)
    expected = {_moved_import_path(p, moves, module) for p in public_before}
    changed = {p for p in public_before if _moved_import_path(p, moves, module) not in public_after}
    changed |= public_after - expected
    return [f"import path {p} changed and the sidecar does not name it" for p in sorted(changed)]


def check_move_sources(
    moves: Sequence[tuple[str, str, str]], before: Sequence[str], module: str, base: str
) -> list[str]:
    """Check 5's other half: each (id, from, to) move's from is a package, or holds one, at base."""
    return [
        f"sidecar {rid}: package {src} is not at {base}"
        for rid, src, _ in moves
        if not any(_is_under(p, f"{module}/{src}") for p in before)
    ]


def _check_scan(rows: Sequence[dict], maps: Mapping[str, Mapping]) -> list[str]:
    """A map's rows are the sidecar rows sharing at least one go, py, files, packages, edits, literals or text entry
    with it."""
    out = []
    for path in sorted(maps):
        m = maps[path]
        mkeys = _entry_keys(_map_entries(m))
        want: dict[str, list[str]] = {}
        for r in rows:
            if _entry_keys(_row_entries(r)) & mkeys:
                for p in r["scan"]:
                    want.setdefault(p, []).append(r["id"])
        have = set(m.get("scan", []))
        out.extend(f"map {path}: scan {p} is not the row's coupling" for p in sorted(have - set(want)))
        for p in sorted(set(want) - have):
            out.extend(f"sidecar {rid}: coupling {p} missing from the map's scan" for rid in want[p])
    return out


def _check_checked(rows: Sequence[dict]) -> list[str]:
    out = []
    for row in rows:
        for p in row["checked"]:
            if not (isinstance(p, str) and (p.endswith(".md") or p.startswith(DOC_DIRS))):
                out.append(f"sidecar {row['id']}: checked {p} is not a document")
    return out


def sidecar_findings(
    rows: Sequence[dict], table: Sequence[Mapping[str, str]], maps: Mapping[str, Mapping]
) -> list[str]:
    """Checks 1, 2 and 7 and the `checked` rule; the findings, one line each."""
    return _check_ids(rows) + _check_table(rows, table) + _check_checked(rows) + _check_scan(rows, maps)


def _git(repo: str, *args: str) -> str:
    r = gorun.run(["git", "-C", repo, *args], cwd=repo, timeout_s=GIT_TIMEOUT_S)
    if r.timed_out or r.exit != 0:
        raise Unreadable(f"git {' '.join(args)}: exit {r.exit}: {r.stderr.strip()}")
    return r.stdout


def _listed_import_paths(trees: mutate.Worktrees, rev: str) -> list[str]:
    """The import paths `go list ./...` prints in a throwaway worktree at rev, with the gate's Go environment."""
    try:
        wt = trees.at(rev, ())
    except mutate.Internal as e:
        raise Unreadable(f"worktree at {rev}: {e}") from e
    argv = ["go", "list", "./..."]
    result = gorun.run(argv, cwd=wt, env={**os.environ, **env.PINNED, "PWD": wt}, timeout_s=GO_LIST_TIMEOUT_S)
    if result.timed_out:
        raise Unreadable(f"go list ./... at {rev}: killed by the wall clock")
    if result.exit != 0:
        first = (result.stderr.strip().splitlines() or [""])[0]
        raise Unreadable(f"go list ./... at {rev}: exit {result.exit}: {first}")
    return result.stdout.split()


def import_paths(base: str, head: str) -> tuple[list[str], list[str]]:
    """`go list ./...` at base and at head; the worktrees are made from the working directory's repository (DA-10) and
    removed before this returns. A worktree left behind is Unreadable too."""
    try:
        with mutate.Worktrees() as trees:
            return _listed_import_paths(trees, base), _listed_import_paths(trees, head)
    except mutate.Internal as e:
        raise Unreadable(str(e)) from e


def _golden_findings(lines: Sequence[str]) -> list[str] | None:
    """The proof's exit-1 lines as findings: a line `astequal: golden: …` opens one (without the `astequal: ` prefix);
    a line not starting `astequal: ` continues the open one (a golden entry's field lines and closing brace), joined
    with a newline. None when there is no line, a continuation opens the output, or a line is of another form."""
    findings: list[str] = []
    for line in lines:
        if line.startswith(PROOF_PREFIX + "golden: "):
            findings.append(line.removeprefix(PROOF_PREFIX))
        elif line.startswith(PROOF_PREFIX) or not findings:
            return None
        else:
            findings[-1] += "\n" + line
    return findings or None


def projected_golden(repo: str, astequal: str, base: str, head: str, through: str) -> list[str]:
    """Check 4's projection: the Go proof's `-project-golden` run in repo over the rows whose wave is at most through.
    Exit 0 → no finding; exit 1 → its findings (_golden_findings; output it cannot read is Unreadable); exit 2, any
    other exit, a binary that does not start or a run killed by the wall clock → Unreadable."""
    argv = [astequal, "-project-golden", SIDECAR, base, head, "--through", through]
    env_go = {**os.environ, **env.PINNED, "PWD": repo}
    try:
        result = gorun.run(argv, cwd=repo, env=env_go, timeout_s=PROJECTION_TIMEOUT_S)
    except OSError as e:
        raise Unreadable(f"astequal -project-golden: {astequal}: {e.strerror}") from e
    if result.timed_out:
        raise Unreadable("astequal -project-golden: killed by the wall clock")
    lines = result.stdout.splitlines()
    if result.exit == 0:
        return []
    findings = _golden_findings(lines) if result.exit == 1 else None
    if findings is not None:
        return findings
    first = (lines or result.stderr.strip().splitlines() or [""])[0]
    raise Unreadable(f"astequal -project-golden: exit {result.exit}: {first}")


def apidiff_dirs(registry: str) -> list[str]:
    """The package directories of the apidiff row: its command's arguments after apidiff.py."""
    try:
        rows = json.loads(registry)["rows"]
        command = next(r["command"] for r in rows if r.get("id") == "apidiff")
        dirs = command[command.index(APIDIFF_SCRIPT) + 1 :]
    except (ValueError, KeyError, TypeError, AttributeError, StopIteration) as e:
        raise Unreadable(f"{REGISTRY}: no apidiff row whose command runs {APIDIFF_SCRIPT}") from e
    if not dirs or not all(isinstance(d, str) for d in dirs):
        raise Unreadable(f"{REGISTRY}: the apidiff row names no package directory")
    return dirs


def _read_bytes(path: str, what: str) -> bytes:
    try:
        with open(path, "rb") as f:
            return f.read()
    except OSError as e:
        raise Unreadable(f"{what}: {e.strerror}") from e


def golden_regenerated(head: str) -> list[str]:
    """Check 4's other half: in a throwaway worktree at head, `go run ./tools/apipartition --write <tmp> <dirs>` with
    the gate's Go environment (dirs: the apidiff row's, from the registry at head); its bytes must be the golden's."""
    try:
        with mutate.Worktrees() as trees, tempfile.TemporaryDirectory(prefix="renameledger-") as tmp:
            wt = trees.at(head, ())
            dirs = apidiff_dirs(_read_bytes(os.path.join(wt, REGISTRY), f"{REGISTRY} at {head}").decode("utf-8"))
            written = os.path.join(tmp, "exports.golden")
            argv = ["go", "run", "./tools/apipartition", "--write", written, *dirs]
            env_go = {**os.environ, **env.PINNED, "PWD": wt}
            result = gorun.run(argv, cwd=wt, env=env_go, timeout_s=APIPARTITION_TIMEOUT_S)
            if result.timed_out:
                raise Unreadable(f"apipartition --write at {head}: killed by the wall clock")
            if result.exit != 0:
                first = (result.stderr.strip().splitlines() or result.stdout.strip().splitlines() or [""])[0]
                raise Unreadable(f"apipartition --write at {head}: exit {result.exit}: {first}")
            same = _read_bytes(written, "apipartition --write") == _read_bytes(
                os.path.join(wt, EXPORTS_GOLDEN), f"{EXPORTS_GOLDEN} at {head}"
            )
    except mutate.Internal as e:
        raise Unreadable(str(e)) from e
    return [] if same else ["golden: not what apipartition --write writes"]


def _commits(repo: str, base: str, head: str) -> list[tuple[str, str, list[tuple[str, str]]]]:
    out = []
    for line in _git(repo, "log", "--reverse", "--format=%H%x00%s", f"{base}..{head}").splitlines():
        sha, _, subject = line.partition("\0")
        fields = _git(repo, "diff-tree", "-r", "-z", "--root", "--no-commit-id", "--no-renames", "--name-status", sha)
        f = fields.split("\0")[:-1]
        out.append((sha, subject, list(zip(f[0::2], f[1::2], strict=True))))
    return out


def ledger_findings(repo: str, base: str, head: str, through: str, astequal: str) -> list[str]:
    rows = parse_sidecar(_git(repo, "show", f"{head}:{SIDECAR}"))
    table = parse_table(_git(repo, "show", f"{head}:{TABLE}"))
    names = _git(repo, "diff", "-z", "--name-only", "--no-renames", "--diff-filter=A", base, head, "--", MAPS)
    added, maps = {}, {}
    for path in sorted(names.split("\0")[:-1]):
        log = _git(repo, "log", "--diff-filter=A", "--format=%H%x00%s", f"{base}..{head}", "--", path).splitlines()
        if not log:
            raise Unreadable(f"map {path}: no commit in {base}..{head} adds it")
        sha, _, subject = log[0].partition("\0")
        added[path] = (sha, subject)
        if not _is_map(path):
            continue
        text = _git(repo, "show", f"{head}:{path}")
        try:
            rename_map.load_map(path, text.encode("utf-8"))
        except rename_map.MapError as e:
            raise Unreadable(str(e)) from e
        maps[path] = json.loads(text)
    on_base = {}
    for path in sorted(_git(repo, "ls-tree", "-r", "-z", "--name-only", base, "--", MAPS).split("\0")[:-1]):
        if not _is_map(path):
            continue
        text = _git(repo, "show", f"{base}:{path}")
        try:
            rename_map.load_map(path, text.encode("utf-8"))
        except rename_map.MapError as e:
            raise Unreadable(str(e)) from e
        on_base[path] = json.loads(text)
    findings = (
        sidecar_findings(rows, table, maps)
        + check_maps(rows, maps, added, through, on_base)
        + check_commits(_commits(repo, base, head), through)
    )
    moves = package_moves(rows, through)
    before, after = import_paths(base, head)
    pairs = [(src, dst) for _, src, dst in moves]
    findings += check_move_sources(moves, before, GO_MODULE_PATH, base) + check_import_paths(
        before, after, pairs, GO_MODULE_PATH
    )
    return findings + projected_golden(repo, astequal, base, head, through) + golden_regenerated(head)


def main(argv: Sequence[str]) -> int:
    """The repository under test is the working directory (DA-10), never this script's own tree: worktrees share one
    object store, so a hash resolves either way, but HEAD names the working directory's tree."""
    signal.signal(signal.SIGCHLD, signal.SIG_DFL)
    term.install()
    try:
        ap = argparse.ArgumentParser(prog="renameledger.py", exit_on_error=False)
        ap.add_argument("base")
        ap.add_argument("head")
        ap.add_argument("--through", required=True, choices=("W1", "W2", "W3"))
        ap.add_argument("--astequal", required=True)
        args = ap.parse_args(list(argv))
        findings = ledger_findings(os.getcwd(), args.base, args.head, args.through, args.astequal)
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
