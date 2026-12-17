"""The test ledger: the sidecar, its view, the maps and every commit of a range agree.

    python3.15 -I -B <proof-worktree>/gate/bench/testledger.py --slice <k>/<N> <base> <head>

run with the repository under test as the working directory. Pure checks over parsed inputs, and an adapter of git.
Exit 0 all hold; 1 one finding per line; 2 an input it cannot read (sidecar, map, plant file, slice result, a Go
proof line) or a git, worktree or tool failure. Every line starts `testledger: `.
"""

import argparse
import ast
import collections
import contextlib
import copy
import dataclasses
import io
import json
import os
import posixpath
import re
import signal
import sys
import tarfile
import tempfile
import tokenize
from collections.abc import Callable, Collection, Mapping, Sequence

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))

from gate import term
from gate.bench import gorun, mutate, nets, rename_map, rename_pybodies, rename_scopes, renamecheck, testlist
from gate.runner import suppressions

GIT_TIMEOUT_S = 60.0
SLICE = re.compile(r"([1-9][0-9]*)/([1-9][0-9]*)")
PREFIX = "testledger: "
SIDECAR = "docs/sprints/s1-1c-13-tests.json"
TABLE = "docs/sprints/s1-1c-13-tests.md"
TOPICS = "gate/testtopics.json"
MAPS = "docs/sprints/s1-1c-13-renames/"
PLANTS = "docs/sprints/s1-1c-13-plants/"
REGISTRY = "gate/registry.json"
LAW = "gate/law.json"
TEST_ROWS_GO = "gate/runner/tests/test_rows_go.py"
TEST_ROWS_PY = "gate/runner/tests/test_rows_pytests.py"
LEDGER_TESTS = "gate/bench/tests/test_testledger.py"
# The history set: git pathspecs of the files that record the past; a leftover there is never a finding.
HISTORY = (
    ":(glob)docs/sprints/s[0-9]*.md",
    ":(glob)docs/sprints/s[0-9]*.json",
    ":(glob)docs/sprints/s[0-9]*/**",
    "docs/sprints/history.md",
    "docs/sprints/decisions.md",
    ":(glob)docs/reviews/**",
)
# The annotated set: documents whose old names stay when a paragraph annotates them (`*(annotated YYYY-MM-DD:`).
ANNOTATED = (":(glob)docs/architecture/adr/*.md", ":(glob)docs/architecture/review/*.md")
# A law commit's paths: the law files the owner reviews, and any Markdown file.
LAW_PATHS = (
    "gate/registry.json",
    "gate/law.json",
    "gate/timing.json",
    "gate/testtopics.json",
    "tools/importcheck/rules.json",
    "docs/architecture/ARCHITECTURE.md",
    ":(glob)docs/architecture/adr/*.md",
    ":(glob)**/*.md",
)
# Python check helpers: a call to one is an assertion unit, red when it raises its exception at the unit's line.
# (resolved callee, exception class); a helper added here is a law-reviewed change.
CHECK_HELPERS = (("gate.wait.until", "gate.wait.WaitTimeout"), ("gate.wait.get", "gate.wait.WaitTimeout"))
PROOF_KINDS = ("astequal: touched ", "astequal: added ", "astequal: kept ", "astequal: computation ")
_ID = r"go:[^\s:]+"
_PLACE = r"[^\s:,]+:[1-9][0-9]*"
_SPAN = r"[^\s:,]+:[1-9][0-9]*-[1-9][0-9]*"
_TAIL = rf"(?: reported in ({_SPAN}(?:,{_SPAN})*))?"
_MARK = r"(?: \((example output|whole test)\))?"
_UNIT_LINE = re.compile(rf"astequal: (touched|added) ({_ID}) ({_PLACE}){_TAIL}{_MARK}")
_KEPT_LINE = re.compile(
    rf"astequal: kept ({_ID}) ({_PLACE}) as ({_PLACE}(?:,{_PLACE})*){_TAIL}( \(before the first change\))?{_MARK}"
)
_COMPUTATION_LINE = re.compile(
    rf"astequal: computation ({_ID}): ([1-9][0-9]*) statements that are not assertions differ"
)
_DEFERRED_LINE = re.compile(
    rf"astequal: rows {_ID} -> {_ID}: race-repeat count=([1-9][0-9]*) tiers=\[([^\]\s]+(?: [^\]\s]+)*)\] "
    r"deferred: (\S+) has no --repeat row yet; the next commit registers one"
)


class Unreadable(Exception):
    """An input the ledger cannot read: exit 2."""


@dataclasses.dataclass(frozen=True)
class UnitLine:
    """One `touched`, `added` or `kept` line of the Go proof: an assertion unit at `place` (`<file>:<line>`) of the
    test `test`; a kept unit's same-text after places in `kept_as`; the report spans of an assertion helper with no
    t.Helper() in `spans` (`<file>:<from>-<to>`); `mark` "", "example output" or "whole test"."""

    kind: str
    test: str
    place: str
    kept_as: tuple[str, ...] = ()
    spans: tuple[str, ...] = ()
    before_first_change: bool = False
    mark: str = ""


@dataclasses.dataclass(frozen=True)
class Computation:
    """A group whose statement sequence differs: its first test, and the count of differing statements."""

    test: str
    n: int


@dataclasses.dataclass(frozen=True)
class Deferral:
    """A first move into a package with no --repeat row yet: the next commit must register one over ./<to>."""

    to: str
    count: int
    tiers: tuple[str, ...]


@dataclasses.dataclass(frozen=True)
class ProofLines:
    units: tuple[UnitLine, ...]
    computations: tuple[Computation, ...]
    deferrals: tuple[Deferral, ...]


def parse_proof_lines(text: str) -> ProofLines:
    """The Go proof's lines the ledger matches plants and deferrals against: each line starting `astequal: touched `,
    `added `, `kept ` or `computation `, or starting `astequal: rows ` and holding ` deferred: `, must parse whole,
    else Unreadable; any other line is not the ledger's (a literal holding "kept" included)."""
    units: list[UnitLine] = []
    computations: list[Computation] = []
    deferrals: list[Deferral] = []
    for line in text.splitlines():
        if line.startswith("astequal: rows ") and " deferred: " in line:
            m = _DEFERRED_LINE.fullmatch(line)
            if m is None:
                raise Unreadable(f'proof line "{line}" does not parse')
            deferrals.append(Deferral(m[3], int(m[1]), tuple(m[2].split(" "))))
        elif not line.startswith(PROOF_KINDS):
            continue
        elif m := _UNIT_LINE.fullmatch(line):
            units.append(UnitLine(m[1], m[2], m[3], spans=_split(m[4]), mark=m[5] or ""))
        elif m := _KEPT_LINE.fullmatch(line):
            units.append(
                UnitLine(
                    "kept",
                    m[1],
                    m[2],
                    kept_as=_split(m[3]),
                    spans=_split(m[4]),
                    before_first_change=bool(m[5]),
                    mark=m[6] or "",
                )
            )
        elif m := _COMPUTATION_LINE.fullmatch(line):
            computations.append(Computation(m[1], int(m[2])))
        else:
            raise Unreadable(f'proof line "{line}" does not parse')
    return ProofLines(tuple(units), tuple(computations), tuple(deferrals))


def _split(joined: str | None) -> tuple[str, ...]:
    return () if joined is None else tuple(joined.split(","))


def in_history(path: str) -> bool:
    """Whether a repository path is in the history set, by git's pathspec rules."""
    return rename_map.in_pathspecs(path, HISTORY)


def in_annotated(path: str) -> bool:
    """Whether a repository path is in the annotated set."""
    return rename_map.in_pathspecs(path, ANNOTATED)


def is_law_path(path: str) -> bool:
    """Whether a path may be in a law commit."""
    return rename_map.in_pathspecs(path, LAW_PATHS)


def slice_bounds(k: int, n_slices: int, n: int) -> tuple[int, int]:
    """The k-th of n_slices even slices of n commits, 1-based: commits i … j-1."""
    return (k - 1) * n // n_slices, k * n // n_slices


def decision_slug(heading: str) -> str:
    """A heading's anchor as GitHub writes it: lower-cased, every character but a letter, a digit, a space, `-` and
    `_` dropped, each space made `-`."""
    kept = "".join(c for c in heading.lower() if c.isalnum() or c in " -_")
    return kept.replace(" ", "-")


# Each row kind's fields: (name, type); a done row also holds done_in.
_STR, _STR_OR_NULL, _INT, _INT_OR_NULL, _STRS = (
    "a string",
    "a string or null",
    "an integer",
    "an integer or null",
    ("an array of strings"),
)
_PLAN = (("lane", _STR), ("wave", _STR_OR_NULL), ("pr", _INT_OR_NULL))
ROW_FIELDS: Mapping[str, tuple[tuple[str, str], ...]] = {
    "file": (
        ("old_path", _STR),
        ("new_path", _STR_OR_NULL),
        ("level", _STR),
        ("proof", _STR),
        ("ids", _STRS),
        ("why", _STR),
        *_PLAN,
        ("commit_group", _STR),
    ),
    "test": (
        ("old_id", _STR_OR_NULL),
        ("new_id", _STR_OR_NULL),
        ("old_file", _STR_OR_NULL),
        ("new_file", _STR_OR_NULL),
        ("level", _STR),
        ("proof", _STR),
        ("ids", _STRS),
        ("asserts", _STR),
        ("coupled", _STRS),
        ("rows_before", _STRS),
        ("rows_after", _STRS),
        *_PLAN,
        ("commit_group", _STR),
    ),
    "subtest": (("old", _STR), ("new", _STR), ("where", _STR), ("ids", _STRS), *_PLAN),
    "helper": (
        ("old", _STR),
        ("new", _STR),
        ("old_file", _STR),
        ("new_file", _STR),
        ("proof", _STR),
        ("callers", _INT),
        ("ids", _STRS),
        *_PLAN,
    ),
    "comment": (("where", _STR), ("ids", _STRS), ("fix", _STR), ("why", _STR), *_PLAN),
    "disposition": (("id", _STR), ("disposition", _STR)),
}
# Each enumerated field's set, by row kind, in the order the messages print it.
ROW_SETS: Mapping[tuple[str, str], tuple[str, ...]] = {
    ("file", "level"): ("unit", "semantics", "scenario", "mixed", "proof-driver", "support", "fixture"),
    ("file", "proof"): ("none", "K4", "K4p", "K5", "merge", "split"),
    ("test", "level"): ("unit", "semantics", "scenario", "proof-driver"),
    ("test", "proof"): ("none", "K3", "K3s", "K4", "K4p", "K5", "K2-del", "merge", "changed"),
    ("helper", "proof"): ("K3", "K4", "K4p", "K5", "merge", "copy", "repoint", "split"),
}
_COMMIT_ID = re.compile(r"[0-9a-f]{40}")
_DONE_IN = re.compile(r"#[0-9]+")


@dataclasses.dataclass(frozen=True)
class Sidecar:
    """The sidecar as parsed: its rows in file order, and each row's key (None for a disposition row)."""

    proof_build: str | None
    topics: tuple[tuple[str, str], ...]
    rows: tuple[Mapping[str, object], ...]
    keys: tuple[str | None, ...]


def _no_duplicates(pairs: list[tuple[str, object]]) -> dict[str, object]:
    out: dict[str, object] = {}
    for key, value in pairs:
        if key in out:
            raise Unreadable(f"not JSON: duplicate key {json.dumps(key, ensure_ascii=False)}")
        out[key] = value
    return out


def _no_constant(name: str) -> object:
    raise Unreadable(f"not JSON: {name}")


def strict_json(text: str) -> object:
    """JSON with no duplicate key at any depth and no NaN or Infinity; raises Unreadable("not JSON: …")."""
    try:
        return json.loads(text, object_pairs_hook=_no_duplicates, parse_constant=_no_constant)
    except ValueError as e:
        raise Unreadable(f"not JSON: {e}") from None


def _typed(value: object, kind: str) -> bool:
    match kind:
        case "a string":
            return isinstance(value, str)
        case "a string or null":
            return value is None or isinstance(value, str)
        case "an integer":
            return isinstance(value, int) and not isinstance(value, bool)
        case "an integer or null":
            return value is None or (isinstance(value, int) and not isinstance(value, bool))
        case _:
            return isinstance(value, list) and all(isinstance(v, str) for v in value)


def row_key(row: Mapping[str, object], split_olds: Collection[str]) -> str | None:
    """A row's key, what a disposition's `fixed by` names: a split successor's (a changed test row sharing its old
    id with another) is `test:<old_id>><new_id>`."""
    match row["kind"]:
        case "file":
            return f"file:{row['old_path']}"
        case "test":
            if row["proof"] == "changed" and row["old_id"] in split_olds:
                return f"test:{row['old_id']}>{row['new_id']}"
            return f"test:{row['old_id'] if row['old_id'] is not None else row['new_id']}"
        case "subtest":
            return f"subtest:{row['old']}"
        case "helper":
            return f"helper:{row['old_file']}:{row['old']}"
        case "comment":
            return f"comment:{row['where']}"
    return None


def parse_sidecar(text: str) -> Sidecar:
    """The sidecar, every row checked against its kind's fields, types and sets; raises Unreadable("sidecar: …"),
    the first failing rule deciding."""
    try:
        return _parse_sidecar(text)
    except Unreadable as e:
        raise Unreadable(f"sidecar: {e}") from None


def _parse_sidecar(text: str) -> Sidecar:
    top = strict_json(text)
    if not isinstance(top, dict) or sorted(top) != ["proof_build", "rows", "schema", "topics"] or top["schema"] != 1:
        raise Unreadable("the top level is exactly schema 1, proof_build, topics and rows")
    build = top["proof_build"]
    if build is not None and not (isinstance(build, str) and _COMMIT_ID.fullmatch(build)):
        raise Unreadable("proof_build must be null or a 40-hex commit id")
    topics = top["topics"]
    if not isinstance(topics, list) or not all(
        isinstance(t, dict) and sorted(t) == ["why", "word"] and _typed(list(t.values()), _STRS) for t in topics
    ):
        raise Unreadable('topics must be an array of {"word", "why"} strings')
    rows = top["rows"]
    if not isinstance(rows, list):
        raise Unreadable("rows must be an array")
    for i, row in enumerate(rows):
        _check_row(i, row)
    olds = collections.Counter(r["old_id"] for r in rows if r["kind"] == "test" and r["proof"] == "changed")
    split_olds = {old for old, n in olds.items() if n > 1}
    keys = tuple(row_key(row, split_olds) for row in rows)
    seen: set[str] = set()
    for i, key in enumerate(keys):
        if key is not None and key in seen:
            raise Unreadable(f"row {i}: {key} listed twice")
        if key is not None:
            seen.add(key)
    return Sidecar(build, tuple((t["word"], t["why"]) for t in topics), tuple(rows), keys)


def _check_row(i: int, row: object) -> None:
    if not isinstance(row, dict):
        raise Unreadable(f"row {i}: not an object")
    kind = row.get("kind")
    if kind not in ROW_FIELDS:
        raise Unreadable(f"row {i}: kind {json.dumps(kind, ensure_ascii=False)} unknown")
    fields = dict(ROW_FIELDS[kind])
    allowed = {"kind", *fields, *(("done_in",) if kind != "disposition" else ())}
    for name in fields:
        if name not in row:
            raise Unreadable(f'row {i}: missing "{name}"')
    for name in row:
        if name not in allowed:
            raise Unreadable(f'row {i}: unknown key "{name}"')
    for name, typ in fields.items():
        if not _typed(row[name], typ):
            raise Unreadable(f"row {i}: {name} must be {typ}")
    for (k, name), values in ROW_SETS.items():
        if k == kind and row[name] not in values:
            raise Unreadable(f'row {i}: {name} "{row[name]}" is not one of {", ".join(values)}')
    if "done_in" in row:
        if not (isinstance(row["done_in"], str) and _DONE_IN.fullmatch(row["done_in"])):
            raise Unreadable(f"row {i}: done_in must be a pull request #<n>")
        if row["pr"] is not None or row["wave"] is not None:
            raise Unreadable(f"row {i}: a done row has no pr or wave")
    if kind == "test" and row["old_id"] is None and row["new_id"] is None:
        raise Unreadable(f"row {i}: a test row names an old or a new id")
    for name in ("old_id", "new_id") if kind == "test" else ():
        if row[name] is not None and rename_map.test_id_problem(str(row[name])):
            raise Unreadable(f"row {i}: {row[name]} is not a test id")


_FIXED_BY = "fixed by "


def check_ids(sidecar: Sidecar) -> list[str]:
    """Check 1: every finding id the sidecar names, in a row's ids or a disposition row, has exactly one disposition
    of a known form, and a `fixed by` names a row listing the id. A comment row with no id needs none."""
    findings: list[str] = []
    listed: dict[str, set[str]] = {}  # row key -> its ids
    named: set[str] = set()
    dispositions: dict[str, list[str]] = {}
    for row, key in zip(sidecar.rows, sidecar.keys, strict=True):
        if row["kind"] == "disposition":
            dispositions.setdefault(str(row["id"]), []).append(str(row["disposition"]))
        else:
            assert key is not None
            ids = {str(i) for i in row["ids"]}
            listed[key] = ids
            named |= ids
    for finding in sorted(named | set(dispositions), key=_id_order):
        given = dispositions.get(finding, [])
        if not given:
            findings.append(f"id {finding} missing")
            continue
        if len(given) > 1:
            findings.append(f"id {finding} doubled")
        for d in given:
            findings += _disposition_findings(finding, d, listed)
    return findings


def _disposition_findings(finding: str, d: str, listed: Mapping[str, set[str]]) -> list[str]:
    if d.startswith(_FIXED_BY):
        key = d.removeprefix(_FIXED_BY)
        if key not in listed:
            return [f"id {finding}: fixed by {key}, which is no row"]
        if finding not in listed[key]:
            return [f"id {finding}: fixed by {key}, which does not list it in ids"]
        return []
    if d.startswith("rejected:"):
        return [] if d.removeprefix("rejected:").strip() else [f"id {finding}: rejected without a reason"]
    if d.startswith("forwarded:"):
        sprint, _, reason = d.removeprefix("forwarded:").partition(":")
        ok = sprint.strip() and reason.strip()
        return [] if ok else [f"id {finding}: forwarded without a sprint and a reason"]
    if d.startswith("gone:"):
        return []
    return [f'id {finding}: disposition "{d}" is not fixed by, rejected:, forwarded: or gone:']


def _id_order(finding: str) -> tuple[str, int, str]:
    """G3-9 before G3-10: the group, then the number."""
    group, _, n = finding.rpartition("-")
    return (group, int(n), "") if n.isdigit() else (finding, -1, finding)


_SLICE_KEYS = (
    "base",
    "commits",
    "head",
    "n",
    "proof_bin_modified",
    "proof_bin_revision",
    "results",
    "schema",
    "tools_clean",
    "tools_revision",
)
_RESULT_KEYS = ("findings", "index", "kind", "plants", "proofs", "sha")
_RANGE = re.compile(r"(0|[1-9][0-9]*):(0|[1-9][0-9]*)")


@dataclasses.dataclass(frozen=True)
class SliceResult:
    """One --prove run's result file: commits i … j-1 of the range, each result a commit's proofs and findings."""

    path: str
    base: str
    head: str
    i: int
    j: int
    n: int
    proof_bin_revision: str
    proof_bin_modified: bool
    tools_revision: str
    tools_clean: bool
    results: tuple[Mapping[str, object], ...]


def parse_slice(path: str, text: str) -> SliceResult:
    """A slice result file; raises Unreadable("slice <path>: …")."""
    try:
        top = strict_json(text)
        if not isinstance(top, dict) or sorted(top) != list(_SLICE_KEYS) or top["schema"] != 1:
            raise Unreadable("the top level is not a slice result")
        m = _RANGE.fullmatch(top["commits"]) if isinstance(top["commits"], str) else None
        if m is None or int(m[1]) > int(m[2]):
            raise Unreadable(f"commits is not <i>:<j>: {top['commits']!r}")
        strings = ("base", "head", "proof_bin_revision", "tools_revision")
        flags = ("proof_bin_modified", "tools_clean")
        if not all(isinstance(top[k], str) for k in strings) or not all(isinstance(top[k], bool) for k in flags):
            raise Unreadable("base, head and the revisions are strings, the two flags booleans")
        if not _typed(top["n"], _INT) or not isinstance(top["results"], list):
            raise Unreadable("n is an integer and results an array")
        for r in top["results"]:
            if not (
                isinstance(r, dict)
                and sorted(r) == list(_RESULT_KEYS)
                and _typed(r["index"], _INT)
                and isinstance(r["sha"], str)
                and isinstance(r["kind"], str)
                and isinstance(r["proofs"], list)
                and isinstance(r["plants"], list)
                and _typed(r["findings"], _STRS)
            ):
                raise Unreadable(f"a result is not {{{', '.join(_RESULT_KEYS)}}}")
    except Unreadable as e:
        raise Unreadable(f"slice {path}: {e}") from None
    return SliceResult(
        path,
        top["base"],
        top["head"],
        int(m[1]),
        int(m[2]),
        top["n"],
        top["proof_bin_revision"],
        top["proof_bin_modified"],
        top["tools_revision"],
        top["tools_clean"],
        tuple(top["results"]),
    )


def parse_rows(text: str) -> Mapping[str, str]:
    """The dry run's --rows file: each key's expectation, "pass" or a finding expected on its commit; raises
    Unreadable("rows: …")."""
    top = strict_json(text)
    if not isinstance(top, dict) or sorted(top) != ["rows", "schema"] or top["schema"] != 1:
        raise Unreadable("rows: the top level is exactly schema 1 and rows")
    rows = top["rows"]
    if not isinstance(rows, dict) or not all(
        isinstance(v, dict) and list(v) == ["expect"] and isinstance(v["expect"], str) and v["expect"]
        for v in rows.values()
    ):
        raise Unreadable('rows: each row is {"expect": "pass" or a finding}')
    return {key: rows[key]["expect"] for key in sorted(rows)}


def pinned_build(sidecar_build: str | None, flag: str | None) -> str | None:
    """The build every slice is held to: the sidecar's proof_build, or --proof-build's while that is null."""
    if flag is None:
        return sidecar_build
    if sidecar_build is not None:
        raise Unreadable(f"--proof-build is for a sidecar with no proof_build; the sidecar names {sidecar_build[:12]}")
    return flag


def collect_findings(
    slices: Sequence[SliceResult],
    base: str,
    head: str,
    shas: Sequence[str],
    proof_build: str | None,
    rows: Mapping[str, str] | None,
    row_commits: Mapping[str, Sequence[int]],
) -> list[str]:
    """The collect, pure: the slices tile 0:n of one range at one base and head, all at the pinned build from a clean
    tree; then the dry rows (each key's one commit judged by its expectation alone); then every other finding the
    slices wrote, each line once."""
    findings: list[str] = []
    n = len(shas)
    if proof_build is None:
        findings.append("collect: the sidecar has no proof_build")
    cover = [0] * n
    by_index: dict[int, list[str]] = {}
    for s in slices:
        if s.base != base:
            findings.append(f"collect: {s.path} is for base {s.base}, not {base}")
        if s.head != head:
            findings.append(f"collect: {s.path} is for head {s.head}, not {head}")
        if s.n != n:
            findings.append(f"collect: {s.path}: n {s.n}, not the range's {n}")
        for r in s.results:
            k, sha = int(r["index"]), str(r["sha"])
            if 0 <= k < n and sha != shas[k]:
                findings.append(f"collect: {s.path}: commit {k} is {sha[:12]}, not {shas[k][:12]}")
            by_index.setdefault(k, []).extend(str(f) for f in r["findings"])
        if proof_build is not None:
            for rev in dict.fromkeys((s.proof_bin_revision, s.tools_revision)):
                if rev != proof_build:
                    findings.append(
                        f"collect: {s.path} proved with {rev[:12]}, not the pinned build {proof_build[:12]}"
                    )
        if s.proof_bin_modified:
            findings.append(f"collect: {s.path}: the proof build was modified")
        if not s.tools_clean:
            findings.append(f"collect: {s.path}: the proof tools' tree was not clean")
        for k in range(s.i, min(s.j, n)):
            cover[k] += 1
    k = 0
    while k < n:
        if cover[k] == 0:
            end = k
            while end < n and cover[end] == 0:
                end += 1
            findings.append(f"collect: commits {k}:{end} are in no slice")
            k = end
            continue
        if cover[k] > 1:
            findings.append(f"collect: commit {k} is in two slices")
        k += 1
    judged: set[int] = set()
    for key, expect in (rows or {}).items():
        named = list(row_commits.get(key, ()))
        if len(named) != 1:
            findings.append(f"dry: {key}: names {len(named)} commits of {base}..{head}")
            continue
        judged.add(named[0])
        got = by_index.get(named[0], [])
        ok = not got if expect == "pass" else len(got) == 1 and expect in got[0]
        if not ok:
            findings.append(f'dry: {key}: expected "{expect}", got {json.dumps(got, ensure_ascii=False)}')
    for k in sorted(by_index):
        if k not in judged:
            findings += by_index[k]
    return list(dict.fromkeys(findings))


def parse_topics(text: str) -> tuple[str, ...]:
    """gate/testtopics.json's words, in file order; raises Unreadable("topics: …")."""
    return tuple(word for word, _ in parse_topic_pairs(text))


def parse_topic_pairs(text: str) -> tuple[tuple[str, str], ...]:
    """gate/testtopics.json's (word, why) pairs, in file order; raises Unreadable("topics: …")."""
    top = strict_json(text)
    if (
        not isinstance(top, dict)
        or sorted(top) != ["schema", "topics"]
        or top["schema"] != 1
        or not isinstance(top["topics"], list)
        or not all(
            isinstance(t, dict) and sorted(t) == ["why", "word"] and _typed(list(t.values()), _STRS)
            for t in top["topics"]
        )
    ):
        raise Unreadable('topics: not {"schema": 1, "topics": [{"word", "why"}]}')
    return tuple((t["word"], t["why"]) for t in top["topics"])


# Go test files every directory may hold, whatever its production files.
GO_FIXED_NAMES = frozenset({"helpers", "helpers_internal", "main", "doc", "example"})
DRIVERS = "gate/proofs/drivers"


def _prefixes(stem: str) -> list[tuple[str, str]]:
    """Each split of a snake_case name into a leading name and the free words after it."""
    words = stem.split("_")
    return [("_".join(words[:k]), "_".join(words[k:])) for k in range(1, len(words) + 1)]


def name_faults(tracked: Sequence[str], topics: Collection[str], registry_rows: Collection[str]) -> list[str]:
    """Check 8's naming rule, the loose reading: a test file's name starts with a module of its package (Go: a file of
    its directory), the name of the directory holding the code it tests (pattern_test.go in internal/pattern, with no
    pattern.go beside it), a listed topic or, for a proof driver, a registry row id (its dashes dropped or made
    underscores); any words after it are free (a driver's leading words, joined, spell the row id with its dashes
    dropped: racestress_root for race-stress-root). Go also allows helpers, helpers_internal, main, doc and example; a
    Python `test_<sub>_…` with <sub> a sub-package needs a module of it next; support modules beside a test count as
    modules, and a support_<name>.py is named as a test is, for the module or topic whose tests it serves, or for a
    module of a sub-package without naming the sub-package. Files under a testdata directory are data."""
    files = sorted(p for p in tracked if "testdata" not in p.split("/"))
    in_dir: dict[str, set[str]] = {}
    subdirs: dict[str, set[str]] = {}
    for path in files:
        directory, _, base = path.rpartition("/")
        in_dir.setdefault(directory, set()).add(base)
        parts = directory.split("/") if directory else []
        for k in range(len(parts)):
            subdirs.setdefault("/".join(parts[:k]), set()).add(parts[k])
    rows = {r.replace("-", "") for r in registry_rows}  # a driver's words spell a row id with its dashes dropped
    faults = []
    for path in files:
        directory, _, base = path.rpartition("/")
        if base.endswith("_test.go"):
            stem = base.removesuffix("_test.go")
            files_here = {b.removesuffix(".go") for b in in_dir[directory] if b.endswith(".go")}
            files_here = {b for b in files_here if not b.endswith("_test")} | _own_name(directory)
            if stem not in GO_FIXED_NAMES and not any(p in files_here or p in topics for p, _ in _prefixes(stem)):
                faults.append(f"name {path}: {stem} names no file of its directory and no listed topic")
        elif base.startswith(("test_", "support_")) and base.endswith(".py"):
            stem = base.partition("_")[2].removesuffix(".py")
            if directory == DRIVERS and base.startswith("test_"):
                if not any(p.replace("_", "") in rows or p in topics for p, _ in _prefixes(stem)):
                    faults.append(f"name {path}: {stem} names no registry row and no listed topic")
                continue
            pkg = directory.removesuffix("/tests") if directory.endswith("/tests") else directory
            named = _python_named(stem, pkg, directory, in_dir, subdirs, topics)
            if not named and base.startswith("support_"):
                inner = {
                    m for sub in subdirs.get(pkg, set()) - {"tests"} for m in _modules(os.path.join(pkg, sub), in_dir)
                }
                named = any(p in inner for p, _ in _prefixes(stem))
            if not named:
                faults.append(f"name {path}: {stem} names no module of {pkg} and no listed topic")
    return faults


def idle_topics(tracked: Sequence[str], topics: Collection[str]) -> list[str]:
    """Each listed topic no tracked test file or support module outside testdata is named for: a word that would
    license a name nothing uses."""
    named: set[str] = set()
    for path in filter(_is_test_or_support, tracked):
        base = path.rpartition("/")[2]
        stem = base.removesuffix("_test.go") if base.endswith(".go") else base.removesuffix(".py").partition("_")[2]
        named.update(p for p, _ in _prefixes(stem))
    return [f"topic {t}: no tracked test file is named for it" for t in sorted(topics) if t not in named]


def _own_name(directory: str) -> set[str]:
    """The directory's own name, its path's last element, which a test of its code may carry as it carries a file's;
    none for the root, which has no name a test file could start with."""
    return {directory.rpartition("/")[2]} - {""}


def _modules(directory: str, in_dir: Mapping[str, set[str]]) -> set[str]:
    return {b.removesuffix(".py") for b in in_dir.get(directory, ()) if b.endswith(".py") and b != "__init__.py"}


def _python_named(
    stem: str,
    pkg: str,
    directory: str,
    in_dir: Mapping[str, set[str]],
    subdirs: Mapping[str, set[str]],
    topics: Collection[str],
) -> bool:
    modules = _modules(pkg, in_dir) | {m for m in _modules(directory, in_dir) if m.startswith("support")}
    modules |= _own_name(pkg)
    subs = subdirs.get(pkg, set()) - {"tests"}
    for name, rest in _prefixes(stem):
        if name in modules or name in topics:
            return True
        if name in subs:
            inner = _modules(f"{pkg}/{name}" if pkg else name, in_dir)
            if not rest or any(p in inner for p, _ in _prefixes(rest)):
                return True
    return False


# History ids a test's comment may still hold, by kind; the sprint id's second form is gate/testnames.json's token
# form (s3_3_1, s11c4) at a boundary that is not a letter or digit.
HISTORY_ID_PATTERNS: tuple[tuple[str, re.Pattern[str]], ...] = (
    ("sprint id", re.compile(r"\bS\d+(?:\.\d+)+[a-z]?(?:-\d+)?\b")),
    ("sprint id", re.compile(r"(?<![A-Za-z0-9])[sS]\d+(?:_\d+[a-z]?(?:_\d+)?|c\d+(?:_\d+)?)(?![A-Za-z0-9])")),
    ("review step", re.compile(r"\bbreak[- ]?its?\b|\bfix[- ]rounds?\b|\bretro\b", re.IGNORECASE)),
    ("decision id", re.compile(r"\bD\d+\b")),
    ("finding id", re.compile(r"\b(?:G\d+[a-z]?|RA|RQ|DA|DQ|NR|WA|BA|PR\d+Q)-\d+\b|\b(?:QB|QA|BK|PQ|PA|CV)\d+\b")),
    ("lane or wave", re.compile(r"\bW\d[a-z]?\b|\blane [A-Z]\d?\b")),
    ("owner date", re.compile(r"\b20\d\d-\d\d-\d\d\b")),
)
# A suppression's metadata value: key=value, the value quoted or one token.
_METADATA_VALUE = re.compile(rf"\b(?:{'|'.join(sorted(suppressions.KEYS))})=(\"[^\"]*\"|\S*)")
REVIEWED_HEADING = "## Reviewed history-id hits"


def _go_comments(text: str) -> list[tuple[int, str]]:
    """Each line's piece of every Go comment, (line, text after // or inside /* */), by go/scanner's rules: no
    comment inside an interpreted, raw or rune literal."""
    out: list[tuple[int, str]] = []
    i, line, n = 0, 1, len(text)
    while i < n:
        c = text[i]
        if c == "\n":
            line += 1
            i += 1
        elif text.startswith("//", i):
            end = text.find("\n", i)
            end = n if end < 0 else end
            out.append((line, text[i + 2 : end]))
            i = end
        elif text.startswith("/*", i):
            end = text.find("*/", i + 2)
            end = n if end < 0 else end
            for k, piece in enumerate(text[i + 2 : end].split("\n")):
                out.append((line + k, piece))
            line += text.count("\n", i, end)
            i = end + 2
        elif c == "`":
            end = text.find("`", i + 1)
            end = n if end < 0 else end
            line += text.count("\n", i, end)
            i = end + 1
        elif c in "\"'":
            i += 1
            while i < n and text[i] not in (c, "\n"):
                i += 2 if text[i] == "\\" else 1
            i += 1
        else:
            i += 1
    return out


def _py_comments(text: str) -> list[tuple[int, str]]:
    """Every Python comment, but one holding noqa or fmt: skip, and every docstring line, as (line, text)."""
    out: list[tuple[int, str]] = []
    lines = text.split("\n")
    for token in tokenize.generate_tokens(io.StringIO(text).readline):
        if token.type != tokenize.COMMENT:
            continue
        if suppressions.NOQA.search(token.string) or any(s in token.string for s in suppressions.SKIPS):
            continue
        out.append((token.start[0], token.string))
    for node in ast.walk(ast.parse(text)):
        if isinstance(node, (ast.Module, ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)) and node.body:
            first = node.body[0]
            constant = isinstance(first, ast.Expr) and isinstance(first.value, ast.Constant)
            if constant and isinstance(first.value.value, str):
                end = first.end_lineno or first.lineno
                out += [(k, lines[k - 1]) for k in range(first.lineno, end + 1)]
    return out


def comment_history_ids(path: str, text: str) -> list[tuple[int, str, str]]:
    """Every history id in the comments and docstrings of one test file or support module: (line, kind, the source
    line stripped), in line and column order. On a Go //nolint comment the suppression metadata's values are data
    that stays, and are not read."""
    pieces = _go_comments(text) if path.endswith(".go") else _py_comments(text)
    lines = text.split("\n")
    hits: list[tuple[int, int, str, str]] = []
    for line, piece in pieces:
        if path.endswith(".go") and suppressions.HONOURED.match(piece):
            piece = _METADATA_VALUE.sub(lambda m: m[0][: m.start(1) - m.start(0)], piece)
        for kind, pattern in HISTORY_ID_PATTERNS:
            for m in pattern.finditer(piece):
                hits.append((line, m.start(), kind, lines[line - 1].strip()))
    return [(line, kind, source) for line, _, kind, source in sorted(set(hits))]


def _cells(row: str) -> list[str]:
    """A Markdown table row's cells, split at each | not escaped as \\|."""
    cells = re.split(r"(?<!\\)\|", row.strip())
    return [c.strip().replace("\\|", "|") for c in cells[1:-1]]


def reviewed_hits(record: str) -> frozenset[tuple[str, str]]:
    """The record's reviewed history-id hits, (file, line text), from the table under its heading: the rows after
    the header and its separator, up to the next heading."""
    lines = record.split("\n")
    if REVIEWED_HEADING not in lines:
        return frozenset()
    rows: list[list[str]] = []
    for line in lines[lines.index(REVIEWED_HEADING) + 1 :]:
        if line.startswith("#"):
            break
        if line.strip().startswith("|"):
            rows.append(_cells(line))
    return frozenset((r[0], r[1]) for r in rows[2:] if len(r) >= 3)


def comment_ids_report(repo: str, head: str, record: str | None) -> tuple[list[str], int]:
    """--comment-ids: each hit not reviewed in the record, and the count of the reviewed ones."""
    reviewed = reviewed_hits(record) if record is not None else frozenset()
    printed: list[str] = []
    skipped = 0
    for path, text in sorted(_tree_texts(repo, head, _is_test_or_support).items()):
        for line, kind, source in comment_history_ids(path, text):
            if (path, source) in reviewed:
                skipped += 1
            else:
                printed.append(f"{path}:{line}: {kind}: {source}")
    return printed, skipped


def _is_test_or_support(path: str) -> bool:
    """A test file or support module outside any testdata directory."""
    base = path.rsplit("/", 1)[-1]
    python = base.endswith(".py") and (base.startswith(("test_", "support_")) or base == "support.py")
    return (base.endswith("_test.go") or python) and "testdata" not in path.split("/")[:-1]


def _tree_texts(repo: str, rev: str, keep: Callable[[str], bool]) -> dict[str, str]:
    """The text of every file at `rev` whose path `keep` accepts, read from one git archive."""
    with tempfile.TemporaryDirectory(prefix="testledger-") as tmp:
        tar = os.path.join(tmp, "tree.tar")
        result = gorun.run(["git", "archive", "--format=tar", "-o", tar, rev], cwd=repo, timeout_s=GIT_TIMEOUT_S)
        if result.exit != 0 or result.timed_out:
            first = (result.stderr.strip().splitlines() or [""])[0]
            raise Unreadable(f"git archive {rev}: exit {result.exit}: {first}")
        texts: dict[str, str] = {}
        with tarfile.open(tar) as archive:
            for member in archive.getmembers():
                if member.isfile() and keep(member.name):
                    data = archive.extractfile(member)
                    assert data is not None
                    texts[member.name] = data.read().decode("utf-8", errors="replace")
        return texts


def range_shas(repo: str, base: str, head: str) -> list[str]:
    """The commits of <base>..<head>, indexed 0 … n-1 in first-parent order, oldest first."""
    argv = ["git", "rev-list", "--reverse", "--first-parent", f"{base}..{head}"]
    result = gorun.run(argv, cwd=repo, timeout_s=GIT_TIMEOUT_S)
    if result.exit != 0 or result.timed_out:
        first = (result.stderr.strip().splitlines() or ["killed by the wall clock" if result.timed_out else ""])[0]
        raise Unreadable(f"git rev-list {base}..{head}: exit {result.exit}: {first}")
    return result.stdout.split()


PROOF_TIMEOUT_S = 600.0  # the plain mode type-checks nothing: it parses two versions of one file
NOT_COMMENT_ONLY = "not a comment-only change: "
DIRECTIVE_CHANGED = "a directive comment changed"


def comment_only_py(before: str, after: str) -> str:
    """ "" when a Python change touches only comments and docstrings: the modules' ASTs equal with the docstrings
    removed (kept as code when either side reads docstrings), and the directive comments equal in order. Else the
    finding's text: the first differing statement, or a directive change."""
    try:
        trees = [ast.parse(before), ast.parse(after)]
    except SyntaxError as e:
        return f"{NOT_COMMENT_ONLY}does not parse: {e.msg} at line {e.lineno}"
    if not any(renamecheck.reads_docstrings(tree) for tree in trees):
        for tree in trees:
            renamecheck.remove_docstrings(tree)
    old, new = (tree.body for tree in trees)
    if ast.dump(trees[0], include_attributes=False) != ast.dump(trees[1], include_attributes=False):
        labels = renamecheck.statement_labels(old if len(old) >= len(new) else new)
        for k, label in enumerate(labels):
            if k >= len(old) or k >= len(new) or ast.dump(old[k]) != ast.dump(new[k]):
                return NOT_COMMENT_ONLY + label
    if renamecheck.directive_comments(before) != renamecheck.directive_comments(after):
        return DIRECTIVE_CHANGED
    return ""


def _go_mod_lines(text: str) -> tuple[list[str], list[str]]:
    """A go.mod's code lines, comments stripped and spaces normalised, and the lines go reads a comment of: each
    `// indirect` requirement."""
    code, indirect = [], []
    for line in text.split("\n"):
        body, _, comment = line.partition("//")
        words = " ".join(body.split())
        if words:
            code.append(words)
            if comment.strip() == "indirect" or comment.strip().startswith("indirect;"):
                indirect.append(words)
    return code, indirect


def comment_only_go_mod(before: str, after: str) -> str:
    """ "" when a go.mod change touches only comments; else the finding's text."""
    (old, old_marks), (new, new_marks) = _go_mod_lines(before), _go_mod_lines(after)
    if old != new:
        first = next((a for a, b in zip(old, new, strict=False) if a != b), (old + new)[min(len(old), len(new))])
        return NOT_COMMENT_ONLY + first
    return DIRECTIVE_CHANGED if old_marks != new_marks else ""


def comment_only_go(astequal: str, parent: str, sha: str, files: Sequence[str]) -> list[str]:
    """Each changed Go file through the Go proof's plain mode, `<astequal> <parent> <sha> <file>` in the working
    directory: its exit 1 or 2 is a finding with the proof's first line."""
    findings = []
    for file in files:
        result = gorun.run([astequal, parent, sha, file], cwd=os.getcwd(), timeout_s=PROOF_TIMEOUT_S)
        if result.timed_out or result.exit not in (0, 1, 2):
            raise Unreadable(f"{astequal} {parent[:12]} {sha[:12]} {file}: exit {result.exit}")
        if result.exit != 0:
            first = (result.stdout.strip().splitlines() or result.stderr.strip().splitlines() or [""])[0]
            findings.append(f"commit {sha[:12]}: {file}: {NOT_COMMENT_ONLY}{first}")
    return findings


def _git_text(repo: str, *argv: str) -> str:
    result = gorun.run(["git", *argv], cwd=repo, timeout_s=GIT_TIMEOUT_S)
    if result.exit != 0 or result.timed_out:
        first = (result.stderr.strip().splitlines() or [""])[0]
        raise Unreadable(f"git {' '.join(argv)}: exit {result.exit}: {first}")
    return result.stdout


def _python_shebang(text: str) -> bool:
    first = text.split("\n", 1)[0]
    return first.startswith("#!") and "python" in first


def comment_commit_findings(repo: str, base: str, head: str, astequal: str) -> tuple[list[str], list[str]]:
    """--comment-commits: every commit of <base>..<head> that only modifies .go files, .py files, Python-shebang
    files and go.mod files is proven comment-only; the subjects of the others (any other path, or a path added or
    deleted) are skipped. (findings, skipped subjects), in range order."""
    findings: list[str] = []
    skipped: list[str] = []
    for sha in range_shas(repo, base, head):
        parent = _git_text(repo, "rev-parse", "--verify", f"{sha}^1").strip()
        status = _git_text(repo, "diff-tree", "-r", "--no-renames", "--name-status", parent, sha).splitlines()
        changes = [tuple(line.split("\t", 1)) for line in status if line]
        texts: dict[str, tuple[str, str]] = {}
        provable = all(kind == "M" for kind, _ in changes)
        for _, path in changes if provable else ():
            if path.endswith(".go"):
                continue
            pair = (_git_text(repo, "show", f"{parent}:{path}"), _git_text(repo, "show", f"{sha}:{path}"))
            if not (path.endswith(".py") or path.rsplit("/", 1)[-1] == "go.mod" or _python_shebang(pair[1])):
                provable = False
                break
            texts[path] = pair
        if not provable:
            skipped.append(_git_text(repo, "log", "-1", "--format=%s", sha).strip())
            continue
        findings += comment_only_go(astequal, parent, sha, sorted(p for _, p in changes if p.endswith(".go")))
        for path, (before, after) in sorted(texts.items()):
            go_mod = path.rsplit("/", 1)[-1] == "go.mod"
            reason = comment_only_go_mod(before, after) if go_mod else comment_only_py(before, after)
            if reason:
                findings.append(f"commit {sha[:12]}: {path}: {reason}")
    return findings, skipped


RACE_SCRIPT = "gate/runner/rows/race.py"
_REPEAT = re.compile(r"--repeat=([1-9][0-9]*)")


def _repeat_rows(registry_text: str) -> dict[str, tuple[int, frozenset[str], tuple[str, ...]]]:
    """Each race.py --repeat row of a registry: its id, then (count, tiers, packages)."""
    top = strict_json(registry_text)
    rows = top.get("rows") if isinstance(top, dict) else None
    if not isinstance(rows, list):
        raise Unreadable("registry: no rows array")
    found = {}
    for row in rows:
        command = row.get("command") if isinstance(row, dict) else None
        if not isinstance(command, list) or RACE_SCRIPT not in command:
            continue
        args = [str(a) for a in command[command.index(RACE_SCRIPT) + 1 :]]
        counts = [int(m[1]) for a in args if (m := _REPEAT.fullmatch(a))]
        if counts:
            packages = tuple(a for a in args if not a.startswith("-"))
            found[str(row.get("id"))] = (counts[0], frozenset(row.get("tiers") or ()), packages)
    return found


def deferral_findings(
    sha: str,
    subject: str,
    deferred: Sequence[Deferral],
    next_commit: tuple[str, str, str, str] | None,
    *,
    span: str,
) -> list[str]:
    """The deferral check, pure: each race-repeat a move commit defers must be met by the next commit on the range,
    which adds a race.py --repeat row of at least its count, holding its tiers, over exactly ./<to>. next_commit is
    (sha, subject, registry at its parent, registry at it), None when none follows; span names the range."""
    findings = []
    for d in deferred:
        head = f'commit {sha[:12]} "{subject}": defers race-repeat for {d.to}, and '
        if next_commit is None:
            findings.append(f"{head}no commit follows it in {span}")
            continue
        next_sha, next_subject, before, after = next_commit
        old = _repeat_rows(before)
        added = [v for k, v in _repeat_rows(after).items() if k not in old]
        if not any(n >= d.count and set(d.tiers) <= tiers and pkgs == (f"./{d.to}",) for n, tiers, pkgs in added):
            findings.append(
                f'{head}the next commit {next_sha[:12]} "{next_subject}" does not register a --repeat row of count at '
                f"least {d.count} and tiers [{' '.join(d.tiers)}] over exactly ./{d.to}"
            )
    return findings


_WAVE = re.compile(r"W([0-9])")


def _landed(row: Mapping[str, object], through: str) -> bool:
    """Whether a row's change is in the tree judged: a done row, or a wave at most --through."""
    wave = row.get("wave")
    if wave is None:
        return True
    m, limit = _WAVE.match(str(wave)), _WAVE.match(through)
    return m is not None and limit is not None and int(m[1]) <= int(limit[1])


def check_tree(
    sidecar: Sidecar,
    tracked: Sequence[str],
    head_ids: Collection[str],
    base_ids: Collection[str],
    registry_rows: Collection[str],
    topics: Collection[str],
    through: str,
    *,
    head: str,
) -> list[str]:
    """Check 8: the tracked test files and support modules equal the file rows' paths (a row of a wave after
    --through at its old path); the test ids listed at <head> equal the ids listed at <base> mapped through the test
    rows of waves at most --through (a rename or move to its new id, a split to its successors, a removal dropped, a
    new test added); and each file is named by the naming rule."""
    expected: dict[str, str] = {}
    for row in sidecar.rows:
        if row["kind"] != "file":
            continue
        path = row["new_path"] if _landed(row, through) else row["old_path"]
        if path is not None:
            expected[str(path)] = f"file:{row['old_path']}"
    files = sorted(p for p in tracked if _is_test_or_support(p))
    findings = [f"tree {p}: no file row" for p in files if p not in expected]
    held = set(files)
    findings += [f"row {key}: {path} is not in the tree" for path, key in sorted(expected.items()) if path not in held]
    findings += _id_findings(sidecar, head_ids, base_ids, through, head)
    return findings + name_faults(tracked, topics, registry_rows)


def _id_findings(
    sidecar: Sidecar, head_ids: Collection[str], base_ids: Collection[str], through: str, head: str
) -> list[str]:
    """Check 8's test-id part: each id at <head> is the table's, and each id the table expects is at <head>."""
    try:
        listed = {testlist.canonical_id(i) for i in head_ids}
        base = sorted(testlist.canonical_id(i) for i in base_ids)
    except testlist.Failure as e:
        raise Unreadable(str(e)) from None
    moves: dict[str, list[tuple[str, str]]] = {}
    removed: set[str] = set()
    expected: dict[str, str | None] = {}  # id -> the key of the row giving it, None for an id no row touches
    for row, key in zip(sidecar.rows, sidecar.keys, strict=True):
        if row["kind"] != "test" or not _landed(row, through):
            continue
        old, new = row["old_id"], row["new_id"]
        if old is None:
            expected[str(new)] = key
        elif new is None:
            removed.add(str(old))
        else:
            moves.setdefault(str(old), []).append((str(new), str(key)))
    for i in base:
        if i in removed:
            continue
        for new, key in moves.get(i, [(i, None)]):
            expected[new] = key
    findings = [f"tree {i}: not the table's new id" for i in sorted(listed - expected.keys())]
    for i in sorted(expected.keys() - listed):
        key = expected[i]
        findings.append(
            f"row {key}: {i} is not a test at {head}"
            if key
            else f"tree {i}: not a test at {head}, and no row removes it"
        )
    return findings


def check_topics(sidecar: Sidecar, topics_text: str, head: str) -> list[str]:
    """During the sprint the sidecar's topics equal gate/testtopics.json's at <head>, word and why."""
    return [] if sidecar.topics == parse_topic_pairs(topics_text) else [f"sidecar topics: not {TOPICS}'s at {head}"]


VIEW_TITLE = "# The S1.1c-13 test table"
VIEW_NOTE = f"Rendered from `{SIDECAR}` by `gate/bench/testledger.py --render`; edit the sidecar and re-render."


def _cell(value: object) -> str:
    """One table cell: null as `null`, an array as its items joined by `, `, `|` escaped and a newline a space."""
    match value:
        case None:
            text = "null"
        case list():
            text = ", ".join(str(v) for v in value)
        case _:
            text = str(value)
    return text.replace("\r\n", " ").replace("\n", " ").replace("\r", " ").replace("|", "\\|")


def render(sidecar: Sidecar) -> str:
    """The view, docs/sprints/s1-1c-13-tests.md, from the sidecar alone. Layout: the title line `# The S1.1c-13 test
    table`, a blank line, the note naming the sidecar and this command, a blank line; then the counts, one list item
    each: `proof_build: <40 hex or null>`, `topics: <n>`, `rows: <n>`, and `<kind> rows: <n>` for the six kinds in the
    schema's order (file, test, subtest, helper, comment, disposition). Then per kind, in that order, a `## <kind>
    rows` heading and one Markdown table: the kind's own fields as columns in the schema's order (done_in last for
    every kind but disposition), its rows in the sidecar's order, a table with no row kept as its header. A cell
    holds null as `null`, an array's items joined by `, `, `|` escaped as `\\|` and a newline as a space. Sections
    are separated by one blank line and the text ends with one newline."""
    counts = collections.Counter(str(row["kind"]) for row in sidecar.rows)
    lines = [VIEW_TITLE, "", VIEW_NOTE, ""]
    lines.append(f"- proof_build: {sidecar.proof_build or 'null'}")
    lines.append(f"- topics: {len(sidecar.topics)}")
    lines.append(f"- rows: {len(sidecar.rows)}")
    lines += [f"- {kind} rows: {counts[kind]}" for kind in ROW_FIELDS]
    for kind, fields in ROW_FIELDS.items():
        columns = [name for name, _ in fields] + (["done_in"] if kind != "disposition" else [])
        lines += ["", f"## {kind} rows", "", "| " + " | ".join(columns) + " |", "|" + "---|" * len(columns)]
        for row in sidecar.rows:
            if row["kind"] == kind:
                lines.append("| " + " | ".join(_cell(row[c]) if c in row else "" for c in columns) + " |")
    return "\n".join(lines) + "\n"


def check_view(sidecar: Sidecar, view: str) -> list[str]:
    """Check 2: the committed view is byte for byte what render writes from the committed sidecar."""
    return [] if view == render(sidecar) else ["table: not what --render writes from the sidecar; re-render it"]


def write_atomically(path: str, text: str) -> None:
    """The file written under a temporary name in its own directory, then renamed over `path`."""
    directory = os.path.dirname(os.path.abspath(path))
    fd, tmp = tempfile.mkstemp(dir=directory, prefix=".testledger-")
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as f:
            f.write(text)
        os.rename(tmp, path)
    except BaseException:
        with contextlib.suppress(FileNotFoundError):
            os.remove(tmp)
        raise


def _braced(ids: Collection[str]) -> str:
    return "{" + ", ".join(sorted(ids)) + "}"


@dataclasses.dataclass
class _MapIds:
    """What the maps do to the base's test ids, each change with the map that made it; keyed by base id."""

    renamed: dict[str, tuple[str, str]] = dataclasses.field(default_factory=dict)
    removed: dict[str, str] = dataclasses.field(default_factory=dict)
    changed: dict[str, str] = dataclasses.field(default_factory=dict)
    successors: dict[str, frozenset[str]] = dataclasses.field(default_factory=dict)
    literals: dict[tuple[str, str], tuple[str, str]] = dataclasses.field(default_factory=dict)


def _map_ids(ordered: Sequence[tuple[str, rename_map.RenameMap]], before_ids: Collection[str]) -> _MapIds:
    """testlist.id_map_of over each map in turn, the ids each map reads being the earlier maps' result."""
    out = _MapIds()
    origin = {i: i for i in before_ids}  # each current id -> its base id
    for path, m in ordered:
        try:
            idmap = testlist.id_map_of([(path, m)], set(origin))
        except testlist.Failure as e:
            raise Unreadable(str(e)) from None
        for old, new in idmap.renamed.items():
            out.renamed[origin.get(old, old)] = (new, path)
        origin = {idmap.renamed.get(i, i): o for i, o in origin.items()}
        for i in idmap.removed:
            out.removed[origin.pop(i, i)] = path
        for i in idmap.changed:
            out.changed[origin.get(i, i)] = path
        for i, into in idmap.successors.items():
            out.successors[origin.get(i, i)] = into
            base = origin.get(i, i)
            if i not in into:
                origin.pop(i, None)
            for s in into:
                origin.setdefault(s, base if s == i else s)
        for i in idmap.changed:
            origin.setdefault(i, i)
        for lit in m.literals:
            for test in lit.test:
                pair = (
                    f"{test}/{testlist.literal_contents(lit.from_)}",
                    f"{test}/{testlist.literal_contents(lit.to)}",
                )
                out.literals[pair] = (path, f"{lit.file}:{lit.line}")
    return out


def check_maps(
    sidecar: Sidecar,
    maps: Mapping[str, rename_map.RenameMap],
    added: Mapping[str, tuple[str, str]],
    on_base: Mapping[str, rename_map.RenameMap],
    through: str,
    before_ids: Collection[str],
) -> list[str]:
    """Check 3, its test-id, subtest and commit parts: the maps of the range, after those already on <base>, against
    the sidecar's test and subtest rows. A row of a wave at most --through (or a done row) must have its map entry;
    every map entry must have a row, of any wave. `added` gives each map of the range its commit (sha, subject)."""
    findings = [
        f'map {path}: commit "{m.commit}" is not the subject of {added[path][0][:12]}'
        for path, m in sorted(maps.items())
        if m.commit != added[path][1]
    ]
    ids = _map_ids([*on_base.items(), *maps.items()], before_ids)
    in_range = set(maps)
    tests = [row for row in sidecar.rows if row["kind"] == "test"]
    landed = [row for row in tests if _landed(row, through)]

    def renames(rows: Sequence[Mapping[str, object]]) -> set[tuple[str, str]]:
        return {
            (str(r["old_id"]), str(r["new_id"]))
            for r in rows
            if r["proof"] not in ("K2-del", "changed") and r["old_id"] and r["new_id"] and r["old_id"] != r["new_id"]
        }

    def changed(rows: Sequence[Mapping[str, object]]) -> dict[str, set[str]]:
        out: dict[str, set[str]] = {}
        for r in rows:
            if r["proof"] == "changed":
                out.setdefault(str(r["old_id"] if r["old_id"] is not None else r["new_id"]), set()).add(
                    str(r["new_id"])
                )
        return out

    side = renames(landed)
    for old, new in sorted(side):
        if ids.renamed.get(old, ("", ""))[0] != new:
            findings.append(f"sidecar {old}: → {new} has no map")
    for old in sorted(str(r["old_id"]) for r in landed if r["new_id"] is None):
        if old not in ids.removed:
            findings.append(f"sidecar {old}: removed has no removed entry")
    for old, news in sorted(changed(landed).items()):
        if old not in ids.changed:
            findings.append(f"sidecar {old}: changed has no changed entry")
            continue
        into = ids.successors.get(old, frozenset({old}))
        if news != into and len(news | into) > 1:
            findings.append(f"sidecar {old}: successors {_braced(news)} are not the map's into {_braced(into)}")
        for new in sorted(news - {old}):
            if new not in ids.changed:
                findings.append(f"sidecar {new}: changed has no changed entry")
    every_rename, every_changed = renames(tests), changed(tests)
    named = set(every_changed) | {n for news in every_changed.values() for n in news}
    removed_rows = {str(r["old_id"]) for r in tests if r["new_id"] is None}
    for old, (new, path) in sorted(ids.renamed.items()):
        if path in in_range and (old, new) not in every_rename:
            findings.append(f"map {path}: {old} → {new} is not in the sidecar")
    for i, path in sorted(ids.removed.items()):
        if path in in_range and i not in removed_rows:
            findings.append(f"map {path}: removed {i} is not in the sidecar")
    for i, path in sorted(ids.changed.items()):
        if path in in_range and i not in named:
            findings.append(f"map {path}: changed {i} is not in the sidecar")
    subtests = [(str(r["old"]), str(r["new"])) for r in sidecar.rows if r["kind"] == "subtest"]
    for row in sidecar.rows:
        if (
            row["kind"] == "subtest"
            and _landed(row, through)
            and (str(row["old"]), str(row["new"])) not in ids.literals
        ):
            findings.append(f"sidecar subtest {row['old']}: no literals entry")
    for pair, (path, place) in sorted(ids.literals.items()):
        if path in in_range and pair not in subtests:
            findings.append(f"map {path}: literals {place} renames a subtest no row lists")
    return findings + _file_and_helper_findings(sidecar, maps, on_base, through)


def _module(path: str) -> str:
    return path.removesuffix(".py").replace("/", ".")


def _go_key(file: str, name: str) -> str:
    """A Go declaration as a map's merges and copies name it: its file's path without .go, then the name."""
    return f"{file.removesuffix('.go')}.{name}"


def _dir(path: str) -> str:
    return path.rpartition("/")[0] or "."


def _file_and_helper_findings(
    sidecar: Sidecar,
    maps: Mapping[str, rename_map.RenameMap],
    on_base: Mapping[str, rename_map.RenameMap],
    through: str,
) -> list[str]:
    """Check 3's file and helper rows, both ways: a K4/K4p file row is a files entry, a K5 one a Go moves entry
    between its directories, a split one a moves entry splitting its module; a helper row a go or py rename (K3), a
    files entry (K4, K4p), a moves entry (K5), a merges drop (merge), a Python copy (copy), a moves decl (repoint) or
    a split (split). Each files entry, merge drop and copy of the range is a row's."""
    every = [*on_base.items(), *maps.items()]
    files = {(f.from_, f.to) for _, m in every for f in m.files}
    moves = [mv for _, m in every for mv in m.moves]
    merges = {(d, mg.keep) for _, m in every for mg in m.merges for d in mg.drop}
    copies = {(c.from_, c.to) for mv in moves for c in mv.copies}
    renames = {(g.object, g.to) for _, m in every for g in m.go} | {(r.object, r.to) for _, m in every for r in m.py}
    findings: list[str] = []
    file_rows = [r for r in sidecar.rows if r["kind"] == "file"]
    helper_rows = [r for r in sidecar.rows if r["kind"] == "helper"]
    for r in file_rows:
        old, new, proof = str(r["old_path"]), r["new_path"], r["proof"]
        if not _landed(r, through) or new is None or new == old or proof in ("none", "merge"):
            continue
        found = {
            "K4": (old, new) in files,
            "K4p": (old, new) in files,
            "K5": any((mv.from_, mv.to) == (_dir(old), _dir(str(new))) for mv in moves),
            "split": any(mv.split and mv.from_ == _module(old) for mv in moves),
        }.get(str(proof), True)
        if not found:
            findings.append(f"sidecar file {old}: → {new} has no map")
    for r in helper_rows:
        if not _landed(r, through):
            continue
        old, new, old_file, new_file = str(r["old"]), str(r["new"]), str(r["old_file"]), str(r["new_file"])
        mod_old, mod_new = _module(old_file), _module(new_file)
        found = {
            "K3": (old, new) in renames,
            "K4": (old_file, new_file) in files,
            "K4p": (old_file, new_file) in files,
            "K5": any((mv.from_, mv.to) == (_dir(old_file), _dir(new_file)) for mv in moves),
            "merge": (_go_key(old_file, old), _go_key(new_file, new)) in merges,
            "copy": (f"{mod_old}:{old}", f"{mod_new}:{new}") in copies,
            "repoint": any(mv.from_ == mod_old and mv.to == mod_new and old in mv.decls for mv in moves),
            "split": any(mv.from_ == mod_old and old in mv.split for mv in moves),
        }.get(str(r["proof"]), True)
        if not found:
            findings.append(f"sidecar helper {old_file}:{old}: {r['proof']} → {new} has no map")
    file_pairs = {(str(r["old_path"]), str(r["new_path"])) for r in file_rows} | {
        (str(r["old_file"]), str(r["new_file"])) for r in helper_rows
    }
    merge_pairs = {
        (_go_key(str(r["old_file"]), str(r["old"])), _go_key(str(r["new_file"]), str(r["new"])))
        for r in helper_rows
        if r["proof"] == "merge"
    }
    copy_pairs = {
        (f"{_module(str(r['old_file']))}:{r['old']}", f"{_module(str(r['new_file']))}:{r['new']}")
        for r in helper_rows
        if r["proof"] == "copy"
    }
    for path, m in sorted(maps.items()):
        for f in m.files:
            if (f.from_, f.to) not in file_pairs:
                findings.append(f"map {path}: files {f.from_} → {f.to} is not in the sidecar")
        for mg in m.merges:
            for d in mg.drop:
                if (d, mg.keep) not in merge_pairs:
                    findings.append(f"map {path}: merges {d} → {mg.keep} is not in the sidecar")
        for mv in m.moves:
            for c in mv.copies:
                if (c.from_, c.to) not in copy_pairs:
                    findings.append(f"map {path}: copies {c.from_} → {c.to} is not in the sidecar")
    return findings


ASSERTION_WITHS = frozenset(
    {"assertRaises", "assertRaisesRegex", "assertWarns", "assertWarnsRegex", "assertLogs", "assertNoLogs"}
)
FUNCTION_BODY = "func(…){…}"  # a nested def's or lambda's body in its statement's text


@dataclasses.dataclass(frozen=True)
class Unit:
    """One assertion unit of a test: its statement's first line, its canonical text (each guard header, then the
    statement), and its mark ("whole test" for a test with no assertion call)."""

    line: int
    text: str
    mark: str = ""


@dataclasses.dataclass(frozen=True)
class UnitSplit:
    """A group's units: the before units no after unit has the text of, the after units no before unit has, and each
    kept before unit with every after unit of its text."""

    touched: tuple[Unit, ...]
    added: tuple[Unit, ...]
    kept: tuple[tuple[Unit, tuple[Unit, ...]], ...]


def _text(node: ast.AST) -> str:
    """A node's canonical text: ast.dump without positions, each nested def's or lambda's body a placeholder."""
    copied = copy.deepcopy(node)
    for inner in ast.walk(copied):
        if isinstance(inner, (ast.FunctionDef, ast.AsyncFunctionDef)):
            inner.body = [ast.Expr(ast.Constant(FUNCTION_BODY))]
        elif isinstance(inner, ast.Lambda):
            inner.body = ast.Constant(FUNCTION_BODY)
    return ast.dump(copied, include_attributes=False)


def _classes(texts: Sequence[str]) -> dict[str, ast.ClassDef]:
    """Every top-level class of the modules, by name (the first module's first)."""
    found: dict[str, ast.ClassDef] = {}
    for text in texts:
        for node in ast.parse(text).body:
            if isinstance(node, ast.ClassDef):
                found.setdefault(node.name, node)
    return found


def _base_name(base: ast.expr) -> str:
    return base.attr if isinstance(base, ast.Attribute) else base.id if isinstance(base, ast.Name) else ""


def _check_helper_names(tree: ast.Module) -> tuple[frozenset[str], frozenset[str]]:
    """How the module spells the pinned check helpers: the bare names imported from their module, and the dotted
    callee texts (`wait.until`, `gate.wait.until`)."""
    bare: set[str] = set()
    dotted: set[str] = set()
    for helper, _ in CHECK_HELPERS:
        module, _, name = helper.rpartition(".")
        package, _, last = module.rpartition(".")
        dotted.add(helper)
        for node in tree.body:
            if isinstance(node, ast.ImportFrom) and node.module == module:
                bare |= {a.asname or a.name for a in node.names if a.name == name}
            if isinstance(node, ast.ImportFrom) and node.module == package:
                dotted |= {f"{a.asname or a.name}.{name}" for a in node.names if a.name == last}
    return frozenset(bare), frozenset(dotted)


class _Asserts:
    """Which calls are assertion calls, for one test class: self.assert*/self.fail, a call passing self, a pinned
    check helper, or self.<m>() where <m> resolves in the class's bases to a method holding one, transitively."""

    def __init__(self, tree: ast.Module, classes: Mapping[str, ast.ClassDef], cls: ast.ClassDef) -> None:
        self.bare, self.dotted = _check_helper_names(tree)
        self.order: list[ast.ClassDef] = []
        pending = [cls]
        while pending:
            c = pending.pop(0)
            if c not in self.order:
                self.order.append(c)
                pending += [classes[n] for b in c.bases if (n := _base_name(b)) in classes]
        self.memo: dict[str, bool] = {}

    def method(self, name: str) -> ast.FunctionDef | ast.AsyncFunctionDef | None:
        for c in self.order:
            for node in c.body:
                if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)) and node.name == name:
                    return node
        return None

    def asserts(self, name: str) -> bool:
        if name not in self.memo:
            self.memo[name] = False  # a cycle holds no assertion through itself
            found = self.method(name)
            self.memo[name] = found is not None and any(self.is_call(n) for n in ast.walk(found))
        return self.memo[name]

    def is_call(self, node: ast.AST) -> bool:
        if not isinstance(node, ast.Call):
            return False
        func = node.func
        on_self = isinstance(func, ast.Attribute) and isinstance(func.value, ast.Name) and func.value.id == "self"
        if on_self and (func.attr.startswith("assert") or func.attr == "fail"):
            return True
        args = [*node.args, *(k.value for k in node.keywords)]
        if any(isinstance(a, ast.Name) and a.id == "self" for a in args):
            return True
        if isinstance(func, ast.Name) and func.id in self.bare:
            return True
        if isinstance(func, ast.Attribute) and ast.unparse(func) in self.dotted:
            return True
        return on_self and self.asserts(func.attr)

    def holds(self, node: ast.AST) -> bool:
        return any(self.is_call(n) for n in ast.walk(node))


def _is_assertion_with(node: ast.stmt) -> bool:
    if not isinstance(node, (ast.With, ast.AsyncWith)):
        return False
    for item in node.items:
        call = item.context_expr
        func = call.func if isinstance(call, ast.Call) else None
        on_self = isinstance(func, ast.Attribute) and isinstance(func.value, ast.Name) and func.value.id == "self"
        if on_self and func.attr in ASSERTION_WITHS:
            return True
    return False


def _children(node: ast.stmt) -> list[tuple[list[ast.stmt], str | None]]:
    """A compound statement's bodies, each with the guard header it adds (None: no header)."""
    match node:
        case ast.If():
            test = _text(node.test)
            return [(node.body, f"if:then:{test}"), (node.orelse, f"if:else:{test}")]
        case ast.For() | ast.AsyncFor():
            loop = f"for:{_text(node.target)}:{_text(node.iter)}"
            return [(node.body, loop), (node.orelse, f"{loop}:else")]
        case ast.While():
            return [(node.body, f"while:{_text(node.test)}"), (node.orelse, f"while:{_text(node.test)}:else")]
        case ast.With() | ast.AsyncWith():
            return [(node.body, "with:" + ";".join(_text(item) for item in node.items))]
        case ast.Try() | ast.TryStar():
            out: list[tuple[list[ast.stmt], str | None]] = [(node.body, None)]
            out += [(h.body, f"except:{_text(h.type) if h.type else ''}:{h.name or ''}") for h in node.handlers]
            return out + [(node.orelse, "try:else"), (node.finalbody, "try:finally")]
        case ast.Match():
            subject = _text(node.subject)
            return [
                (c.body, f"case:{subject}:{_text(c.pattern)}:{_text(c.guard) if c.guard else ''}") for c in node.cases
            ]
        case ast.FunctionDef() | ast.AsyncFunctionDef() | ast.ClassDef():
            return [(node.body, None)]
    return []


def _header(node: ast.stmt) -> ast.stmt:
    """A compound statement with its bodies emptied: the part a call in its header belongs to."""
    copied = copy.copy(node)
    for field in ("body", "orelse", "finalbody", "handlers", "cases"):
        if hasattr(copied, field):
            setattr(copied, field, [])
    return copied


def assertion_units(module_text: str, qualname: str, support: Mapping[str, str]) -> list[Unit]:
    """A Python test's assertion units (§5.5.2): each statement holding an assertion call, with its guard (the
    headers of every enclosing if/else, for, while, with, except clause and match case up to the method's body); an
    assertion `with` (assertRaises and its kin) is one unit, its body included; a nested def or lambda adds no header
    and is walked in place. support maps each support module the test module imports (repo path) to its text, for the
    base classes' methods. A test with no assertion call is its own unit at its def line, marked "whole test"."""
    tree = ast.parse(module_text)
    cls_name, _, method = qualname.partition(".")
    classes = _classes([module_text, *(support[p] for p in sorted(support))])
    cls = classes.get(cls_name)
    test = (
        None
        if cls is None
        else next(
            (n for n in cls.body if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef)) and n.name == method), None
        )
    )
    if cls is None or test is None:
        raise Unreadable(f"{qualname} is no test method of the module")
    asserts = _Asserts(tree, classes, cls)
    units: list[Unit] = []

    def walk(body: Sequence[ast.stmt], guards: tuple[str, ...]) -> None:
        for node in body:
            if _is_assertion_with(node):
                units.append(Unit(node.lineno, "\n".join([*guards, _text(node)])))
                continue
            children = _children(node)
            if not children:
                if asserts.holds(node):
                    units.append(Unit(node.lineno, "\n".join([*guards, _text(node)])))
                continue
            header = _header(node)
            if not isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)) and asserts.holds(header):
                units.append(Unit(node.lineno, "\n".join([*guards, _text(header)])))
            for inner, guard in children:
                walk(inner, guards if guard is None else (*guards, guard))

    walk(test.body, ())
    return units or [Unit(test.lineno, "(whole test)", "whole test")]


CALLABLE_FORMS = {"assertRaises": 2, "assertWarns": 2, "assertRaisesRegex": 3, "assertWarnsRegex": 3}


def _is_bare_check(node: ast.stmt) -> bool:
    """A self.assert*(…) or self.fail(…) expression statement whose arguments hold no call (a builtin or a conversion
    is a call), and not a callable form (assertRaises(E, f, …) and its kin call f)."""
    call = node.value if isinstance(node, ast.Expr) else None
    if not isinstance(call, ast.Call) or not isinstance(call.func, ast.Attribute):
        return False
    func = call.func
    if not (isinstance(func.value, ast.Name) and func.value.id == "self"):
        return False
    if not (func.attr.startswith("assert") or func.attr == "fail"):
        return False
    if func.attr in CALLABLE_FORMS and len(call.args) >= CALLABLE_FORMS[func.attr]:
        return False
    args = [*call.args, *(k.value for k in call.keywords)]
    return not any(isinstance(inner, ast.Call) for a in args for inner in ast.walk(a))


def _labelled(node: ast.stmt) -> tuple[str, list[tuple[str, list[ast.stmt], ast.AST | None]]]:
    """A compound statement's kind and its bodies, each with its path label and the clause header of its own (an
    except clause, a match case) that is an element too."""
    match node:
        case ast.If():
            return "if", [("then", node.body, None), ("else", node.orelse, None)]
        case ast.For() | ast.AsyncFor():
            return "for", [("body", node.body, None), ("else", node.orelse, None)]
        case ast.While():
            return "while", [("body", node.body, None), ("else", node.orelse, None)]
        case ast.With() | ast.AsyncWith():
            return "with", [("body", node.body, None)]
        case ast.Try() | ast.TryStar():
            handlers = [(f"except#{j}", h.body, _header(h)) for j, h in enumerate(node.handlers, 1)]
            return "try", [
                ("body", node.body, None),
                *handlers,
                ("else", node.orelse, None),
                ("finally", node.finalbody, None),
            ]
        case ast.Match():
            return "match", [(f"case#{j}", c.body, c.pattern) for j, c in enumerate(node.cases, 1)]
        case ast.FunctionDef() | ast.AsyncFunctionDef():
            return "func", [("body", node.body, None)]
        case ast.ClassDef():
            return "class", [("body", node.body, None)]
    return "", []


def _walk_sequence(body: Sequence[ast.stmt], path: str, out: list[tuple[str, str]]) -> None:
    """S's elements of one body, in source order: every statement but a bare check, every header with its text, each
    nested body under its path element."""
    counts: collections.Counter[str] = collections.Counter()
    for node in body:
        kind, bodies = _labelled(node)
        if not kind:
            if not _is_bare_check(node):
                out.append((path, _text(node)))
            continue
        counts[kind] += 1
        out.append((path, _text(_header(node))))
        for label, inner, clause in bodies:
            where = f"{path}/{kind}#{counts[kind]}:{label}"
            if clause is not None:
                guard = node.cases[int(label.partition("#")[2]) - 1].guard if isinstance(node, ast.Match) else None
                out.append((where, _text(clause) + ("" if guard is None else f" if {_text(guard)}")))
            _walk_sequence(inner, where, out)


def statement_sequence(
    module_text: str, qualname: str, support: Mapping[str, str], *, path: str
) -> tuple[tuple[str, str], ...]:
    """S of one Python test (§5.5.2, §2.6.3): (path, text) of every element of its body (root `test`), then of every
    function and method rename_pybodies.reached_helpers gives (root `helper:<key>`, its def line first) in key order,
    then every other module-level object it reaches (`pkg:<key>`, a table) in key order. A text is ast.dump without
    positions, a nested def's or lambda's body a placeholder; path is the test module's repository path."""
    tree = ast.parse(module_text)
    cls_name, _, method = qualname.partition(".")
    cls = next((n for n in tree.body if isinstance(n, ast.ClassDef) and n.name == cls_name), None)
    test = (
        None
        if cls is None
        else next(
            (n for n in cls.body if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef)) and n.name == method), None
        )
    )
    if test is None:
        raise Unreadable(f"{qualname} is no test method of {path}")
    out: list[tuple[str, str]] = []
    _walk_sequence(renamecheck.without_docstring(test.body), "test", out)
    modules = {path: module_text, **support}
    module = path.removesuffix(".py").replace("/", ".")
    reached = rename_pybodies.reached_helpers(modules, [f"{module}:{qualname}"])
    index = rename_scopes.index_modules(dict(modules))
    objects: list[tuple[str, str]] = []
    for key in sorted(reached):
        node = rename_pybodies.object_node(index, key)
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            out.append((f"helper:{key}", _text(_header(node))))
            _walk_sequence(renamecheck.without_docstring(node.body), f"helper:{key}", out)
        elif node is not None and not isinstance(node, ast.ClassDef):
            objects.append((f"pkg:{key}", _text(node)))
    return (*out, *objects)


def classify_units(before: Sequence[Unit], after: Sequence[Unit]) -> UnitSplit:
    """Touched, added and kept units by canonical text (§2.6.3): a before unit is kept when an after unit has its
    text; a text with more before units than after leaves the last before units touched, one with more after units
    the last after units added."""
    after_by: dict[str, list[Unit]] = {}
    for u in after:
        after_by.setdefault(u.text, []).append(u)
    before_by: dict[str, list[Unit]] = {}
    for u in before:
        before_by.setdefault(u.text, []).append(u)
    touched, kept = [], []
    for text, units in before_by.items():
        n = len(after_by.get(text, []))
        kept += [(u, tuple(after_by[text])) for u in units[:n]]
        touched += units[n:]
    added = [u for text, units in after_by.items() for u in units[len(before_by.get(text, [])) :]]
    return UnitSplit(
        tuple(sorted(touched, key=lambda u: u.line)),
        tuple(sorted(added, key=lambda u: u.line)),
        tuple(sorted(kept, key=lambda pair: pair[0].line)),
    )


PLANT_KEYS = (
    "id",
    "assertion",
    "file",
    "find",
    "replace",
    "patch",
    "before",
    "after",
    "timeout",
    "added",
    "successor",
    "parent_find",
)
_GO_DURATION = re.compile(r"(?:[0-9]+(?:\.[0-9]+)?(?:ns|us|µs|ms|s|m|h))+")
_PLACE_FORM = re.compile(r"[^\s:]+:[1-9][0-9]*")


@dataclasses.dataclass(frozen=True)
class PlantTarget:
    """A plant's before or after run: a Go test (pkg, test) or a Python id (py), and a subtest when given."""

    pkg: str | None = None
    test: str | None = None
    py: str | None = None
    subtest: str | None = None


@dataclasses.dataclass(frozen=True)
class Plant:
    """One plant of a plant file (§5.5.1): its mutation (file, find and replace, or patch), the assertion unit it
    targets, its runs' targets, and its marks."""

    id: str
    assertion: str
    after: PlantTarget
    before: PlantTarget | None = None
    file: str | None = None
    find: str | None = None
    replace: str | None = None
    patch: str | None = None
    timeout: str = "120s"
    added: bool = False
    successor: str | None = None
    parent_find: str | None = None


def _target(value: object) -> PlantTarget | None:
    if not isinstance(value, dict) or not all(isinstance(v, str) and v for v in value.values()):
        return None
    keys = set(value) - {"subtest"}
    if keys == {"pkg", "test"}:
        return PlantTarget(pkg=value["pkg"], test=value["test"], subtest=value.get("subtest"))
    if keys == {"py"}:
        return PlantTarget(py=value["py"], subtest=value.get("subtest"))
    return None


def parse_plants(path: str, text: str) -> list[Plant]:
    """A plant file, every plant checked; raises Unreadable("plant file <path>: …"), the first failing rule
    deciding."""
    try:
        return _parse_plants(text)
    except Unreadable as e:
        raise Unreadable(f"plant file {path}: {e}") from None


def _parse_plants(text: str) -> list[Plant]:
    top = strict_json(text)
    if not isinstance(top, dict) or sorted(top) != ["plants", "schema"] or top["schema"] != 1:
        raise Unreadable("the top level is exactly schema 1 and plants, a non-empty array")
    if not isinstance(top["plants"], list) or not top["plants"]:
        raise Unreadable("the top level is exactly schema 1 and plants, a non-empty array")
    plants: list[Plant] = []
    seen: set[str] = set()
    for k, raw in enumerate(top["plants"]):
        plant = _plant(k, raw)
        if plant.id in seen:
            raise Unreadable(f"plant {k}: id {plant.id} listed twice")
        seen.add(plant.id)
        plants.append(plant)
    return plants


def _plant(k: int, raw: object) -> Plant:
    if not isinstance(raw, dict):
        raise Unreadable(f"plant {k}: not an object")
    for key in sorted(raw):
        if key not in PLANT_KEYS:
            raise Unreadable(f'plant {k}: unknown key "{key}"')
    for key in ("id", "assertion", "after"):
        if key not in raw:
            raise Unreadable(f'plant {k}: missing "{key}"')
    for key in ("id", "assertion", "file", "find", "replace", "patch", "timeout", "successor", "parent_find"):
        if key in raw and not isinstance(raw[key], str):
            raise Unreadable(f"plant {k}: {key} must be a string")
    triple = [key for key in ("file", "find", "replace") if key in raw]
    if not ((len(triple) == 3 and "patch" not in raw) or (not triple and "patch" in raw)):
        raise Unreadable(f"plant {k}: the mutation is file, find and replace, or patch")
    if "added" in raw and raw["added"] is not True:
        raise Unreadable(f"plant {k}: added is true or absent")
    added = raw.get("added") is True
    if added and "before" in raw:
        raise Unreadable(f"plant {k}: an added plant has no before target")
    if not added and "before" not in raw:
        raise Unreadable(f"plant {k}: before is missing; only an added plant has none")
    if "parent_find" in raw and not (added and "find" in raw):
        raise Unreadable(f"plant {k}: parent_find is for an added plant with a find")
    targets: dict[str, PlantTarget | None] = {}
    for side in ("before", "after"):
        if side in raw:
            targets[side] = _target(raw[side])
            if targets[side] is None:
                raise Unreadable(f"plant {k}: {side} names a Go test (pkg, test) or a Python id (py)")
    if not re.fullmatch(r"\S+", raw["id"]):
        raise Unreadable(f"plant {k}: id is one printable token")
    timeout = raw.get("timeout", "120s")
    if not _GO_DURATION.fullmatch(timeout):
        raise Unreadable(f"plant {k}: timeout {timeout} is not a Go duration")
    if "successor" in raw and not _PLACE_FORM.fullmatch(raw["successor"]):
        raise Unreadable(f"plant {k}: successor is <file>:<line>")
    after = targets["after"]
    assert after is not None
    return Plant(
        id=raw["id"],
        assertion=raw["assertion"],
        after=after,
        before=targets.get("before"),
        file=raw.get("file"),
        find=raw.get("find"),
        replace=raw.get("replace"),
        patch=raw.get("patch"),
        timeout=timeout,
        added=added,
        successor=raw.get("successor"),
        parent_find=raw.get("parent_find"),
    )


WORKFLOWS = (":(glob).github/workflows/*.yml",)
MARKER_PATHS = ("gate/current-sprint", "gate/sprints.json")
TURN_ON_ROWS = ("testimports", "testnames")
TURN_ON_DRIVERS = ("gate/proofs/drivers/test_testimports_planted.py", "gate/proofs/drivers/test_testnames_planted.py")
DRIVERS_DIR = "gate/proofs/drivers/"
SPRINT = "S1.1c-13"


def _entries(text: str | None, key: str) -> dict[str, dict]:
    """A registry's rows or a law file's instruments, by id; {} for an absent file."""
    if text is None:
        return {}
    top = strict_json(text)
    entries = top.get(key) if isinstance(top, dict) else None
    if not isinstance(entries, list) or not all(isinstance(e, dict) for e in entries):
        raise Unreadable(f"no {key} array")
    return {str(e.get("id")): e for e in entries}


def _is_repeat_row(row: Mapping[str, object]) -> bool:
    command = row.get("command")
    return isinstance(command, list) and RACE_SCRIPT in command and any(_REPEAT.fullmatch(str(a)) for a in command)


def _gains_packages(before: object, after: object) -> bool:
    """A list that keeps its items in order and only gains package arguments after them."""
    if not isinstance(before, list) or not isinstance(after, list) or after[: len(before)] != before:
        return False
    return all(isinstance(a, str) and not a.startswith("-") for a in after[len(before) :])


def _registration_keeps(ident: str, before: Mapping[str, object], after: Mapping[str, object]) -> bool:
    """An entry a row registration may change only so: race's command and expected_scope gain packages, proofs'
    min_wants moves (the floor pin holds its count); every other entry is unchanged."""
    loose = {"race": ("command", "expected_scope"), "proofs": ("min_wants",)}.get(ident, ())
    if {k: v for k, v in before.items() if k not in loose} != {k: v for k, v in after.items() if k not in loose}:
        return False
    if ident == "race":
        return all(_gains_packages(before.get(k), after.get(k)) for k in loose if k in before or k in after)
    return True


def _without_rows(text: str, rows: Collection[str]) -> str:
    """test_rows_go.py's dump with the added rows taken out: their SLOWEST_CI_S entries, the RaceStressBudget methods
    naming them, and their ids in every list of strings."""
    tree = ast.parse(text)
    names = {r.replace("-", "_") for r in rows}
    for node in ast.walk(tree):
        if isinstance(node, ast.Dict):
            pairs = [
                (k, v)
                for k, v in zip(node.keys, node.values, strict=True)
                if not (isinstance(k, ast.Constant) and k.value in rows)
            ]
            node.keys, node.values = [k for k, _ in pairs], [v for _, v in pairs]
        elif isinstance(node, ast.List):
            node.elts = [e for e in node.elts if not (isinstance(e, ast.Constant) and e.value in rows)]
        elif isinstance(node, ast.ClassDef) and node.name == "RaceStressBudget":
            node.body = [
                n
                for n in node.body
                if not (isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef)) and any(m in n.name for m in names))
            ] or [ast.Pass()]
    return ast.dump(tree, include_attributes=False)


def _walls_out(text: str) -> str:
    """test_rows_go.py's dump with SLOWEST_CI_S's values blanked: a stress-wall commit changes those alone."""
    tree = ast.parse(text)
    for node in tree.body:
        targets = node.targets if isinstance(node, ast.Assign) else []
        if any(isinstance(x, ast.Name) and x.id == "SLOWEST_CI_S" for x in targets) and isinstance(
            node.value, ast.Dict
        ):
            node.value.values = [ast.Constant(0) for _ in node.value.values]
    return ast.dump(tree, include_attributes=False)


def _timeouts_out(row: Mapping[str, object]) -> dict[str, object]:
    """A --repeat row without its go timeout and its timeout_s; any other row as it is."""
    if not _is_repeat_row(row):
        return dict(row)
    command = [re.sub(r"^--timeout=.*", "--timeout=", str(a)) for a in list(row.get("command") or [])]
    return {**{k: v for k, v in row.items() if k != "timeout_s"}, "command": command}


def _workflow_findings(short: str, paths: Sequence[str], texts: Mapping, generated: Mapping[str, str]) -> list[str]:
    return [
        f"{short}: {p}: not what generate.py writes"
        for p in paths
        if rename_map.in_pathspecs(p, WORKFLOWS) and texts[p][1] != generated.get(p)
    ]


def _row_spec_swapped(before: str, after: str) -> bool:
    """A driver's turn-on: the ROW_SPEC assignment gone and each use read through support.registry_row(ROW)."""
    old, new = ast.parse(before), ast.parse(after)
    old.body = [
        n
        for n in old.body
        if not (isinstance(n, ast.Assign) and any(isinstance(x, ast.Name) and x.id == "ROW_SPEC" for x in n.targets))
    ]

    class Swap(ast.NodeTransformer):
        def visit_Call(self, node: ast.Call) -> ast.AST:
            self.generic_visit(node)
            if ast.unparse(node) == "support.registry_row(ROW)":
                return ast.Name("ROW_SPEC", ast.Load())
            return node

    return ast.dump(Swap().visit(new), include_attributes=False) == ast.dump(old, include_attributes=False)


def _adds_only_tree_names(before: str, after: str) -> bool:
    new = ast.parse(after)
    new.body = [n for n in new.body if not (isinstance(n, ast.ClassDef) and n.name == "TreeNames")]
    return ast.dump(new, include_attributes=False) == ast.dump(ast.parse(before), include_attributes=False)


def _body_change_allows(rmap: rename_map.RenameMap, map_path: str) -> Callable[[str], bool]:
    """The paths a body-change commit may change: its map, the plant files it names, the registry and law with
    integer edits, and the test and support files of the listed tests (a new test module beside them included)."""
    plants = {p for c in rmap.changed for p in (c.proof.plants or ())}
    edits = {REGISTRY, LAW} if rmap.edits else set()
    go_dirs: set[str] = set()
    py_dirs: set[str] = set()
    for i in {c.id for c in rmap.changed} | {s for c in rmap.changed for s in c.into}:
        if i.startswith("go:"):
            package = i.removeprefix("go:").rpartition(".")[0]
            go_dirs.add("." if package == testlist.GO_MODULE else package.removeprefix(testlist.GO_MODULE + "/"))
        elif i.startswith("py:"):
            py_dirs.add("/".join(i.removeprefix("py:").split(".")[:-3]))

    def allows(path: str) -> bool:
        directory, _, base = path.rpartition("/")
        if path == map_path or path in plants or path in edits:
            return True
        if base.endswith("_test.go") and (directory or ".") in go_dirs:
            return True
        python = base.startswith(("test_", "support_")) or base == "support.py"
        return base.endswith(".py") and python and directory in py_dirs

    return allows


def commit_kind(
    sha: str,
    subject: str,
    changes: Sequence[tuple[str, str]],
    rmap: rename_map.RenameMap | None,
    texts: Mapping[str, tuple[str | None, str | None]],
    generated: Mapping[str, str],
) -> tuple[str, list[str]]:
    """Check 4, pure: the one kind a commit is (§5.4), from its changed paths ((status, path) against its first
    parent), the map it adds, each changed path's (before, after) text that a kind's rule reads, and the workflows
    gate/ci/generate.py writes at the commit; with the findings that kind's rule makes."""
    head, short = f'commit {sha[:12]} "{subject}"', f"commit {sha[:12]}"
    unknown = ("", [f"{head}: not a kind the ledger knows"])
    paths = sorted({p for _, p in changes})
    maps = sorted(p for s, p in changes if s == "A" and p.startswith(MAPS) and p.endswith(".json"))
    if len(maps) > 1:
        return "", [f"{head}: adds {len(maps)} maps"]
    if maps:
        if rmap is None:
            raise Unreadable(f"{maps[0]} at {sha[:12]}: not loaded")
        group = rename_map.map_group(rmap)
        if group == "re-anchor":
            return ("re-anchor", []) if paths == sorted({"gate/nets.json", maps[0]}) else unknown
        if group == "body change":
            allows = _body_change_allows(rmap, maps[0])
            ok = all(allows(p) for p in paths)
            return "body change", [] if ok else [f"{head}: a body-change commit changes only the tests it lists"]
        return group, []
    if not paths:
        return unknown
    if all(p.endswith(".md") or (p == SIDECAR and TABLE in paths) for p in paths):
        return "docs", []
    if set(paths) <= set(MARKER_PATHS):
        return "marker", []
    reg = [_entries(texts.get(REGISTRY, (None, None))[k], "rows") for k in (0, 1)] if REGISTRY in paths else [{}, {}]
    law = [_entries(texts.get(LAW, (None, None))[k], "instruments") for k in (0, 1)] if LAW in paths else [{}, {}]
    added_rows = sorted(set(reg[1]) - set(reg[0]))
    added = sorted(set(law[1]) - set(law[0]))
    turn_on_paths = {REGISTRY, LAW, *TURN_ON_DRIVERS, LEDGER_TESTS}
    turn_on_shape = all(p in turn_on_paths or p.endswith(".md") for p in paths)
    if added_rows == list(TURN_ON_ROWS) and added == list(TURN_ON_ROWS) and turn_on_shape:
        return "turn-on", _turn_on_findings(short, paths, texts, reg, law)
    if added:
        return "row registration", _registration_findings(head, short, paths, texts, generated, reg, law, added)
    if all(is_law_path(p) for p in paths):
        return "law", []
    stress = {REGISTRY, TEST_ROWS_GO}
    if all(p in stress or p.endswith(".md") or rename_map.in_pathspecs(p, WORKFLOWS) for p in paths):
        return "stress wall", _stress_wall_findings(short, paths, texts, generated, reg)
    if all(p.endswith((".go", ".py")) or p in (SIDECAR, TABLE) for p in paths):
        return "comment", []
    return unknown


def _registration_findings(
    head: str,
    short: str,
    paths: Sequence[str],
    texts: Mapping[str, tuple[str | None, str | None]],
    generated: Mapping[str, str],
    reg: Sequence[dict[str, dict]],
    law: Sequence[dict[str, dict]],
    added: Sequence[str],
) -> list[str]:
    findings: list[str] = []
    proofs = {str(p.get("path")) for i in added for p in law[1][i].get("proofs", ()) if isinstance(p, dict)}
    allowed = {REGISTRY, LAW, TEST_ROWS_GO, TEST_ROWS_PY}
    for p in paths:
        if p.startswith(DRIVERS_DIR) and p not in proofs:
            findings.append(f"{short}: {p} is no proof of an instrument this commit adds")
        elif not (p in allowed or p in proofs or p.endswith(".md") or rename_map.in_pathspecs(p, WORKFLOWS)):
            findings.append(f"{head}: {p} is not a path a row registration changes")
    for i in added:
        if law[1][i].get("lands_in") != SPRINT:
            findings.append(f"{short}: {i} lands in {law[1][i].get('lands_in')}, not {SPRINT}")
    added_rows = sorted(set(reg[1]) - set(reg[0]))
    for file, (before, after) in ((REGISTRY, reg), (LAW, law)):
        for ident in sorted(before):
            if ident not in after or not _registration_keeps(ident, before[ident], after[ident]):
                findings.append(f"{short}: {file}: a row registration changes {ident}")
    if TEST_ROWS_GO in paths:
        old, new = texts[TEST_ROWS_GO]
        if old is None or new is None or _without_rows(new, added_rows) != _without_rows(old, ()):
            findings.append(f"{short}: {TEST_ROWS_GO}: a row registration changes more than its rows' entries")
    for ident in added_rows:
        if _is_repeat_row(reg[1][ident]) and reg[1][ident].get("blocking") is not True:
            findings.append(f"{short}: {ident}: a stress row registered non-blocking")
    return findings + _workflow_findings(short, paths, texts, generated)


def _stress_wall_findings(
    short: str,
    paths: Sequence[str],
    texts: Mapping[str, tuple[str | None, str | None]],
    generated: Mapping[str, str],
    reg: Sequence[dict[str, dict]],
) -> list[str]:
    more = False
    if REGISTRY in paths:
        before, after = ({k: _timeouts_out(v) for k, v in side.items()} for side in reg)
        more = before != after
    if TEST_ROWS_GO in paths:
        old, new = texts[TEST_ROWS_GO]
        more = more or old is None or new is None or _walls_out(old) != _walls_out(new)
    findings = [f"{short}: a stress-wall commit changes more than walls and stress timeouts"] if more else []
    return findings + _workflow_findings(short, paths, texts, generated)


def _turn_on_findings(
    short: str,
    paths: Sequence[str],
    texts: Mapping[str, tuple[str | None, str | None]],
    reg: Sequence[dict[str, dict]],
    law: Sequence[dict[str, dict]],
) -> list[str]:
    findings: list[str] = []
    for driver in TURN_ON_DRIVERS:
        if driver in paths:
            old, new = texts[driver]
            if old is None or new is None or not _row_spec_swapped(old, new):
                findings.append(f"{short}: {driver}: the turn-on changes more than ROW_SPEC")
    if LEDGER_TESTS in paths:
        old, new = texts[LEDGER_TESTS]
        if old is None or new is None or not _adds_only_tree_names(old, new):
            findings.append(f"{short}: {LEDGER_TESTS}: the turn-on adds more than TreeNames")
    for file, (before, after) in ((REGISTRY, reg), (LAW, law)):
        for ident in sorted((set(before) | set(after)) - set(TURN_ON_ROWS)):
            if before.get(ident) != after.get(ident):
                findings.append(f"{short}: {file}: the turn-on changes {ident}")
    return findings


@dataclasses.dataclass(frozen=True)
class GroupUnits:
    """A group's assertion units by place (`<file>:<line>`): the touched before units, the added after units, each
    kept before unit with its same-text after places and whether it lies before the first change (no plant asked),
    and the count of non-assertion statements that differ (0 when the statement sequence is equal)."""

    touched: tuple[str, ...] = ()
    added: tuple[str, ...] = ()
    kept: tuple[tuple[str, tuple[str, ...], bool], ...] = ()
    computation: int = 0


def units_from_lines(lines: ProofLines, olds: Collection[str], news: Collection[str]) -> GroupUnits:
    """A Go group's units from the proof's lines: touched and kept lines of its old tests, added lines of its after
    tests, and its computation line."""
    touched = tuple(u.place for u in lines.units if u.kind == "touched" and u.test in olds)
    added = tuple(u.place for u in lines.units if u.kind == "added" and u.test in news)
    kept = tuple(
        (u.place, u.kept_as, u.before_first_change) for u in lines.units if u.kind == "kept" and u.test in olds
    )
    computation = sum(c.n for c in lines.computations if c.test in olds or c.test in news)
    return GroupUnits(touched, added, kept, computation)


def plant_target_id(target: PlantTarget) -> str:
    """A plant target as a test id: go:<import path>.<test> or py:<id>."""
    if target.py is not None:
        return f"py:{target.py}"
    package = testlist.GO_MODULE if target.pkg in (".", "") else f"{testlist.GO_MODULE}/{target.pkg}"
    return f"go:{package}.{target.test}"


def _test_dir(test_id: str) -> str:
    """The directory of a test id: a Go package's repo directory, or a Python test module's directory."""
    if test_id.startswith("go:"):
        package = test_id.removeprefix("go:").rpartition(".")[0]
        return "." if package == testlist.GO_MODULE else package.removeprefix(testlist.GO_MODULE + "/")
    return "/".join(test_id.removeprefix("py:").split(".")[:-3])


def _mutated_files(plant: Plant) -> list[str]:
    if plant.file is not None:
        return [plant.file]
    return [path for path, _ in mutate.parse_patch(plant.patch or "")]


def plant_findings(
    entry: str,
    kind: str,
    olds: Collection[str],
    news: Collection[str],
    units: GroupUnits,
    lost: Sequence[str],
    plants: Sequence[Plant],
    exceptions: Sequence[rename_map.PlantException],
    approved: Mapping[tuple[str, str], str],
    decision_anchors: Collection[str],
    is_test_file: Callable[[str], bool],
    *,
    map_path: str,
    mutations: Mapping[str, str],
) -> list[str]:
    """§5.5.3, pure, for one `changed` or `removed` entry (kind): every touched unit, every kept unit after the first
    change when the statement sequence differs, every lost subtest and every added unit covered by its plant or an
    owner-approved exception; each plant's targets, unit, successor and mutation judged. A plant mutating a test file
    (but an added plant's own) raises Unreadable. mutations gives each plant's canonical mutated text; approved maps
    the record's (map path, unit) rows to their decision link."""
    for p in plants:
        for file in _mutated_files(p):
            if is_test_file(file) and not (p.added and p.assertion.rpartition(":")[0] == file):
                raise Unreadable(f"plant {p.id}: {file} is a test file; a plant mutates the code a test checks")
    prefix = f"{kind} {entry}: "
    kept_places = {b for b, _, _ in units.kept}
    units_here = set(units.touched) | kept_places | {f"subtest:{x}" for x in lost}
    findings: list[str] = []
    after_keys: dict[str, tuple[str, ...]] = {}
    for p in plants:
        if p.before is not None and plant_target_id(p.before) not in olds:
            findings.append(f"plant {p.id}: before {plant_target_id(p.before)} is not {_braced(olds)}")
        after = plant_target_id(p.after)
        if after not in news:
            where = f"a test of {_test_dir(entry)}" if kind == "removed" else _braced(news)
            findings.append(f"plant {p.id}: after {after} is not {where}")
        if p.added and p.assertion not in units.added:
            findings.append(f"plant {p.id}: added, but {p.assertion} is not an assertion the change adds")
        elif not p.added and p.assertion not in units_here:
            findings.append(f"plant {p.id}: {p.assertion} is not an assertion unit of this change")
        if p.successor is not None and (p.added or p.assertion not in units.touched or p.successor not in units.added):
            findings.append(f"plant {p.id}: successor {p.successor} is not an assertion the change adds")
        twins = next((afters for b, afters, _ in units.kept if b == p.assertion), None)
        after_keys[p.id] = (
            (p.successor,) if p.successor else (p.assertion,) if p.added else twins if twins is not None else (after,)
        )
    first_of: dict[str, str] = {}
    for p in plants:
        key = mutations.get(p.id, p.id)
        if key in first_of and after_keys[first_of[key]] != after_keys[p.id]:
            findings.append(f"plant {p.id}: the same mutation as plant {first_of[key]} covers another assertion")
        first_of.setdefault(key, p.id)
    exempt = {e.unit for e in exceptions}
    covered = {p.assertion for p in plants if not p.added}
    for place in units.touched:
        if place not in covered and place not in exempt:
            findings.append(f"touched assertion {place} has no plant")
    for place, _, before_first in units.kept if units.computation else ():
        if not before_first and place not in covered and place not in exempt:
            findings.append(
                f"kept assertion {place} has no plant; the change alters {units.computation} statements that are "
                "not assertions"
            )
    findings += [f"lost subtest {x} has no plant" for x in lost if f"subtest:{x}" not in covered]
    named = {p.assertion for p in plants if p.added} | {p.successor for p in plants if p.successor}
    findings += [f"added assertion {place} has no plant" for place in units.added if place not in named]
    for e in exceptions:
        if e.unit in units.added or e.unit in covered or e.unit not in set(units.touched) | kept_places:
            findings.append(f"exception {e.unit} is not a kept or touched unit without a plant")
            continue
        link = approved.get((map_path, e.unit))
        if link is None:
            findings.append(f"exception {e.unit} has no owner approval in the record")
        elif not link.startswith("decisions.md#") or link.partition("#")[2] not in decision_anchors:
            findings.append(f"exception {e.unit}: the record's decision link {link} names no decision")
    return [prefix + f for f in findings]


_GO_FAILURE = re.compile(r"^\s+(\S+\.go):([0-9]+): ", re.MULTILINE)
_PY_FRAME = re.compile(r'^\s*File "([^"]+)", line ([0-9]+)', re.MULTILINE)
_PY_HEADER = re.compile(r"^(FAIL|ERROR): \S+ \(([^)]+)\)(?: (.+))?$")
_RULE = "=" * 70
_DASHES = "-" * 70


@dataclasses.dataclass(frozen=True)
class Failures:
    """Where a run failed (§5.5.4): Go, each (file base name, line) of a t.Error-form line; Python, each (repo path,
    line) of a FAIL block's frames. The failing subtests (Go `TestX/sub`, Python `<test id>/<sub path>`), the Examples
    failing by an output mismatch, whether anything panicked, and each Python ERROR block's (exception class,
    frames)."""

    lines: frozenset[tuple[str, int]] = frozenset()
    subtests: frozenset[str] = frozenset()
    examples: frozenset[str] = frozenset()
    panicked: bool = False
    errors: tuple[tuple[str, frozenset[tuple[str, int]]], ...] = ()


def failed_at(language: str, output: str, worktree: str) -> Failures:
    """Where a plant run failed, pure. Go reads the run's stdout, go test -json's events as go1.27.4 writes them (the
    raw run: an `OutputType: "error"` event only without -v); Python reads the run's stderr, where pyshim's
    TextTestRunner writes the FAIL: and ERROR: blocks; worktree is the prefix stripped from a frame's path."""
    return _go_failed_at(output) if language == "go" else _py_failed_at(output, worktree)


def _go_failed_at(output: str) -> Failures:
    events = mutate.events(output)
    lines: set[tuple[str, int]] = set()
    erring: set[str] = set()
    for e in events:
        kind, text, test = e.get("OutputType"), str(e.get("Output", "")), str(e.get("Test") or "")
        if e.get("Action") != "output" or kind not in ("error", "error-continue"):
            continue
        if kind == "error":
            first = _GO_FAILURE.match(text)
            found = [first.groups()] if first else []
        else:
            found = _GO_FAILURE.findall(text)
        if not found and kind == "error":
            continue
        lines |= {(posixpath.basename(f), int(n)) for f, n in found}
        erring.add(test)
    failed = {str(e.get("Test")) for e in events if e.get("Action") == "fail" and e.get("Test")}
    panicking = {
        str(e.get("Test") or "")
        for e in events
        if e.get("Action") == "output" and str(e.get("Output", "")).startswith("panic: ")
    }
    examples = set()
    for name in failed:
        said = [str(e.get("Output")) for e in events if e.get("Test") == name and e.get("Action") == "output"]
        mismatch = "got:\n" in said and "want:\n" in said[said.index("got:\n") :]
        if name.startswith("Example") and mismatch and name not in panicking:
            examples.add(name)
    subtests = {name for name in failed & erring if "/" in name}
    return Failures(frozenset(lines), frozenset(subtests), frozenset(examples), bool(panicking))


def _py_blocks(stderr: str) -> list[tuple[str, str, str, list[str]]]:
    """unittest's FAIL: and ERROR: blocks: (FAIL or ERROR, test id, sub path, the block's lines)."""
    lines = stderr.split("\n")
    blocks = []
    k = 0
    while k < len(lines):
        m = _PY_HEADER.match(lines[k + 1]) if lines[k] == _RULE and k + 1 < len(lines) else None
        if m is None:
            k += 1
            continue
        body = []
        j = k + 2
        while (
            j < len(lines)
            and lines[j] != _RULE
            and not (lines[j] == _DASHES and lines[j + 1 : j + 2] and lines[j + 1].startswith("Ran "))
        ):
            body.append(lines[j])
            j += 1
        blocks.append((m[1], m[2], m[3] or "", body))
        k = j
    return blocks


def _frames(body: Sequence[str], worktree: str) -> frozenset[tuple[str, int]]:
    prefix = worktree.rstrip("/") + "/"
    return frozenset((f.removeprefix(prefix), int(n)) for f, n in _PY_FRAME.findall("\n".join(body)))


def _exception_class(body: Sequence[str]) -> str:
    """A block's exception: the class on its last unindented `Class: message` (or bare `Class`) line."""
    named = [m[1] for line in body if (m := re.match(r"([A-Za-z_][\w.]*)(?::|$)", line)) and m[1] != "Traceback"]
    return named[-1] if named else ""


def _py_failed_at(stderr: str, worktree: str) -> Failures:
    lines: set[tuple[str, int]] = set()
    subtests: set[str] = set()
    errors = []
    for kind, test_id, sub, body in _py_blocks(stderr):
        if kind == "FAIL":
            lines |= _frames(body, worktree)
            if sub:
                subtests.add(f"{test_id}/{sub}")
        else:
            errors.append((_exception_class(body), _frames(body, worktree)))
    return Failures(frozenset(lines), frozenset(subtests), errors=tuple(errors))


def judge_check_helper(code: int, said: str, stderr: str, test_id: str, unit: str, worktree: str) -> str:
    """A check helper's plant run, judged directly (§5.5.4): caught when the run exits 1, pyshim reports one error and
    no failure, unittest ran 1 test, and the one ERROR block's exception is a pinned helper's class with a frame at
    the unit's line; else invalid."""
    counts = re.findall(r"^Ran (\d+) tests? in ", stderr, re.MULTILINE)
    if code != 1 or said != f"pyshim: {test_id}: failed: 0 failures, 1 errors" or counts[-1:] != ["1"]:
        return "invalid"
    errors = _py_failed_at(stderr, worktree).errors
    file, _, line = unit.rpartition(":")
    classes = {exception for _, exception in CHECK_HELPERS}
    if len(errors) == 1 and errors[0][0] in classes and (file, int(line)) in errors[0][1]:
        return "caught"
    return "invalid"


@dataclasses.dataclass(frozen=True)
class PlantRun:
    """One plant run (§5.5.4): the plant, the revision and target run, the control's and the plant's mutate outcomes
    ("" when the control is not green), nets.judge's word, the failure places failed_at read (`<file>:<line>`), the
    word expected ("caught", or "passes" for an added plant's parent run), the run's timeout, the places a caught run
    must fail at (any one; the unit's line and the lines inside its report spans, or a lost subtest's
    `subtest:<test id>/<sub path>`; () when any failure counts), and the failing subtests in a lost subtest's form."""

    plant: str
    rev: str
    target: str
    control: str
    outcome: str
    word: str
    at: tuple[str, ...] = ()
    expect: str = "caught"
    timeout: str = "120s"
    wanted: tuple[str, ...] = ()
    refused: str = ""
    subtests: tuple[str, ...] = ()


def _at_place(found: str, wanted: str) -> bool:
    """A failure place at a wanted place: Go prints a file's base name, Python its repository path."""
    file, _, line = wanted.rpartition(":")
    return found in (wanted, f"{posixpath.basename(file)}:{line}")


def failing_subtests(target: PlantTarget, failures: Failures) -> tuple[str, ...]:
    """A run's failing subtests as a lost subtest names them (`<test id>/<sub path>`): Go's go test spelling under
    the target's package, Python's as unittest's header gives it; sorted."""
    if target.py is not None:
        return tuple(sorted(f"py:{name}" for name in failures.subtests))
    package = plant_target_id(target).rpartition(".")[0]
    return tuple(sorted(f"{package}.{name}" for name in failures.subtests))


# A Go token, as far as finding a statement's end needs: a comment, a string, raw string or rune literal (whose
# brackets do not count), a newline, an identifier or number (a selector chain in one), ++, --, or one character.
_GO_TOKEN = re.compile(
    r"//[^\n]*|/\*.*?\*/|`[^`]*`"
    r"""|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'"""
    r"|\n|[\w.]+|\+\+|--|\S",
    re.DOTALL,
)
_GO_WORDS = re.compile(r"[\w.]*\w")
# The keywords after which Go inserts no semicolon at a line's end (break, continue, fallthrough and return end one).
_GO_KEYWORDS = frozenset(
    (
        "case",
        "chan",
        "const",
        "default",
        "defer",
        "else",
        "for",
        "func",
        "go",
        "goto",
        "if",
        "import",
        "interface",
        "map",
        "package",
        "range",
        "select",
        "struct",
        "switch",
        "type",
        "var",
    )
)


def _ends_go_line(token: str) -> bool:
    """Whether Go inserts a semicolon after `token` at a line's end: after an identifier (not a keyword but break,
    continue, fallthrough or return), a literal, ++, -- or a closing bracket."""
    if token in ("++", "--", ")", "]", "}") or token[:1] in ('"', "'", "`"):
        return True
    return bool(_GO_WORDS.fullmatch(token)) and token not in _GO_KEYWORDS


def _go_statement_lines(text: str, line: int) -> tuple[int, ...]:
    """The lines of the Go statement starting on `line`: its tokens up to the first newline outside brackets where Go
    inserts a semicolon, the lines inside a function literal's body left out (the literal's own lines kept)."""
    starts = [0, *(m.end() for m in re.finditer("\n", text))]
    if not 1 <= line <= len(starts):
        return ()
    at, depth, last, first = line, 0, "", True
    funcs: list[int] = []  # the depth of each func keyword whose body has not opened yet
    bodies: list[int] = []  # the depth inside each open function literal body
    lines: set[int] = set()
    for m in _GO_TOKEN.finditer(text, starts[line - 1]):
        token = m[0]
        newlines = token.count("\n")
        if token == "\n" or token.startswith("/*") and newlines:
            if depth == 0 and _ends_go_line(last):
                break
            at += newlines
            continue
        if token.startswith(("//", "/*")):
            continue
        if token == "func" and not first:
            funcs.append(depth)
        elif token in "([{":
            if token == "{" and funcs and funcs[-1] == depth:
                funcs.pop()
                if not bodies:
                    lines.add(at)
                bodies.append(depth + 1)
            depth += 1
        elif token in ")]}":
            if depth == 0:
                break
            if bodies and bodies[-1] == depth:
                bodies.pop()
            depth -= 1
            funcs = [d for d in funcs if d <= depth]
        if not bodies:
            lines.update(range(at, at + newlines + 1))
        at += newlines
        last, first = token, False
    return tuple(sorted(lines))


def _py_statement_lines(text: str, line: int) -> tuple[int, ...]:
    """The lines of the outermost Python statement starting on `line`, from its syntax tree."""
    try:
        tree = ast.parse(text)
    except SyntaxError, ValueError:
        return ()
    ends = [n.end_lineno or line for n in ast.walk(tree) if isinstance(n, ast.stmt) and n.lineno == line]
    return tuple(range(line, max(ends) + 1)) if ends else ()


def statement_lines(path: str, text: str, line: int) -> tuple[int, ...]:
    """The lines of the statement starting on `line` of a test file (Go, or Python for a .py path), sorted. go test
    reports a call's failure at the call's own line, which may be a later line of its statement; (line,) when no
    statement starts there."""
    found = _py_statement_lines(text, line) if path.endswith(".py") else _go_statement_lines(text, line)
    return found or (line,)


def _text_in(worktree: str, path: str) -> str | None:
    """A repository file's text in a worktree; None when it has none there (absent, outside it, or not UTF-8)."""
    if posixpath.isabs(path) or ".." in path.split("/"):
        return None
    try:
        with open(os.path.join(worktree, path), encoding="utf-8") as f:
            return f.read()
    except OSError, UnicodeDecodeError:
        return None


def wanted_places(
    places: Sequence[str], spans: Mapping[str, Sequence[str]], read: Callable[[str], str | None] | None = None
) -> tuple[str, ...]:
    """The places a caught run may fail at (any one) for the units it must fail at, on either side: each unit's
    place, the other lines of its statement (read gives a repository file's text at the run's revision, None when
    it has none), then the places inside its report spans (spans, by place); () when any failure counts."""
    wanted: list[str] = []
    for place in places:
        wanted.append(place)
        file, _, line = place.rpartition(":")
        text = read(file) if read is not None and not place.startswith("subtest:") and line.isdigit() else None
        if text is not None:
            wanted += [f"{file}:{n}" for n in statement_lines(file, text, int(line)) if n != int(line)]
        wanted += spans.get(place, ())
    return tuple(wanted)


def _caught_at(r: PlantRun, wanted: str) -> bool:
    """A caught run at a wanted place: a lost subtest's when that subtest (a Go subtest's own subtests included)
    failed, at any line; a unit's place when a failure line is at it."""
    if wanted.startswith("subtest:"):
        name = wanted.removeprefix("subtest:")
        nested = name.startswith("go:")
        return any(s == name or (nested and s.startswith(name + "/")) for s in r.subtests)
    return any(_at_place(a, wanted) for a in r.at)


def run_findings(runs: Sequence[PlantRun]) -> list[str]:
    """§5.5.4's run findings, pure: a control not green proves nothing; a caught run must be caught at one of its
    wanted places; an added plant's parent run must pass."""
    findings = []
    for r in runs:
        rev = r.rev[:12]
        if r.refused:
            findings.append(f"plant {r.plant}: {r.refused}")
        elif r.control != "green":
            findings.append(f"plant {r.plant}: {nets.control_reason(r.target, r.control, r.timeout)} at {rev}")
        elif r.expect == "passes":
            if r.word == "tolerance failed":
                findings.append(f"plant {r.plant}: added, but caught by {r.target} at {rev}; the assertion is not new")
            elif r.word != "passes":
                findings.append(f"plant {r.plant}: {r.target} at {rev} did not pass without its assertion: {r.word}")
        elif r.word != "caught":
            findings.append(f"plant {r.plant} is not caught by {r.target} at {rev}")
        elif r.wanted and not any(_caught_at(r, w) for w in r.wanted):
            lines = ", ".join(r.at) or "nothing"
            findings.append(
                f"plant {r.plant}: {r.target} at {rev} failed, but not at {r.wanted[0]} (it failed at {lines}, or by a "
                "panic or an error)"
            )
    return findings


def _plant_spec(p: Plant, parent: str, sha: str) -> dict[str, object]:
    """A plant as mutate's --expect entry: its mutation, its before target at the parent (an added plant's at the
    commit) and its after target at the commit."""
    spec: dict[str, object] = {"id": p.id, "expect": {"old": "red", "new": "red"}}
    spec |= {"patch": p.patch} if p.patch is not None else {"file": p.file, "find": p.find, "replace": p.replace}
    before = p.before or p.after
    for side, target in (("old", before), ("new", p.after)):
        for key in ("test", "subtest", "py"):
            if getattr(target, key) is not None:
                spec[f"{side}_{key}"] = getattr(target, key)
    if p.after.pkg is not None:
        spec["pkg"] = p.after.pkg
    spec["old_rev"], spec["new_rev"] = (sha, sha) if p.added else (parent, sha)
    return spec


def run_plants(
    plants: Sequence[Plant],
    parent: str,
    sha: str,
    trees: mutate.Worktrees,
    scratch: str,
    *,
    spans: Mapping[str, tuple[str, ...]] | None = None,
    twins: Mapping[str, tuple[str, ...]] | None = None,
) -> list[PlantRun]:
    """§5.5.4: each plant's control and plant runs through mutate's raw path, before at the parent (a non-added
    plant) and after at the commit, judged by nets.judge and attributed by failed_at. spans gives a unit's report
    spans as places, by the unit's place on either side; twins a kept unit's same-text after places. A unit's
    statement lines are read from its file in the clean worktree at each side's revision. A plant mutate refuses is
    a run with that refusal."""
    runs: list[PlantRun] = []
    args = mutate.run_args()
    for p in plants:
        try:
            e = mutate.entry(_plant_spec(p, parent, sha), p.timeout, expect=True)
            if not e.new.py:
                mutate.check_compiled([e], False, trees, sha, False)
        except mutate.Refused as err:
            runs.append(PlantRun(p.id, sha, "", "", "", "refused", refused=str(err)))
            continue
        units = (p.successor,) if p.successor else (p.assertion,) if p.added else (twins or {}).get(p.assertion, ())
        sides = [] if p.added or p.before is None else [(parent, e.old, p.before, e.old_changes, (p.assertion,))]
        for rev, side, target, changes, places in [*sides, (sha, e.new, p.after, e.changes, units)]:
            name = side.py if side.py else f"./{e.pkg} {side.full}"
            wt = trees.at(rev, ())
            wanted = wanted_places(places, spans or {}, lambda file, wt=wt: _text_in(wt, file))
            control, _, _ = mutate.run_side(e, side, args, scratch, trees, rev, (), raw=True)
            outcome, at, subtests = "", (), ()
            if control == "green":
                outcome, result, _ = mutate.run_side(e, side, args, scratch, trees, rev, changes, raw=True)
                language = "py" if side.py else "go"
                failures = failed_at(language, result.stderr if side.py else result.stdout, wt)
                at = tuple(sorted(f"{f}:{n}" for f, n in failures.lines))
                subtests = failing_subtests(target, failures)
            word = nets.judge(control, outcome or None, "caught").word
            runs.append(
                PlantRun(p.id, rev, name, control, outcome, word, at, "caught", p.timeout, wanted, subtests=subtests)
            )
    return runs


def _read(path: str) -> str:
    try:
        with open(path, encoding="utf-8") as f:
            return f.read()
    except (OSError, UnicodeDecodeError) as e:
        raise Unreadable(f"{path}: {e}") from None


def collect_mode(
    repo: str, base: str, head: str, results: Sequence[str], rows_path: str | None, proof_build: str | None
) -> list[str]:
    """--collect: the slices against the range <base>..<head>, the sidecar's proof_build read at <head> (or
    --proof-build's while that is null), and the dry run's rows when given. A row key names its commits by subject
    (`commit:<subject>`); a sidecar row key needs the maps' reading, which this mode does not hold yet."""
    if proof_build is not None and not _COMMIT_ID.fullmatch(proof_build):
        raise Unreadable(f"--proof-build {proof_build}: not a 40-hex commit id")
    base_id = _git_text(repo, "rev-parse", "--verify", f"{base}^{{commit}}").strip()
    head_id = _git_text(repo, "rev-parse", "--verify", f"{head}^{{commit}}").strip()
    sidecar = parse_sidecar(_git_text(repo, "show", f"{head_id}:{SIDECAR}"))
    build = pinned_build(sidecar.proof_build, proof_build)
    slices = [parse_slice(path, _read(path)) for path in results]
    shas = range_shas(repo, base_id, head_id)
    rows = None if rows_path is None else parse_rows(_read(rows_path))
    row_commits: dict[str, list[int]] = {}
    if rows is not None:
        subjects = _git_text(repo, "log", "--reverse", "--first-parent", "--format=%s", f"{base_id}..{head_id}")
        lines = subjects.split("\n")[: len(shas)]
        for key in rows:
            if not key.startswith("commit:"):
                raise Unreadable(f"rows: {key}: a sidecar row key needs the maps' reading, not built in --collect")
            row_commits[key] = [k for k, s in enumerate(lines) if s == key.removeprefix("commit:")]
    return collect_findings(slices, base_id, head_id, shas, build, rows, row_commits)


def _parser(mode: str) -> argparse.ArgumentParser:
    ap = argparse.ArgumentParser(prog=f"testledger.py {mode}", exit_on_error=False)
    match mode:
        case "--slice":
            ap.add_argument("slice")
            ap.add_argument("base")
            ap.add_argument("head")
        case "--comment-ids":
            ap.add_argument("head")
            ap.add_argument("--since")
        case "--comment-commits":
            ap.add_argument("base")
            ap.add_argument("head")
            ap.add_argument("--astequal", required=True)
        case "--render":
            ap.add_argument("sidecar")
            ap.add_argument("out")
        case "--collect":
            ap.add_argument("base")
            ap.add_argument("head")
            ap.add_argument("results", nargs="+")
            ap.add_argument("--rows")
            ap.add_argument("--proof-build")
    return ap


def run_mode(argv: Sequence[str], repo: str) -> tuple[list[str], int]:
    """One mode of the command line: the lines to print and the exit code. Every line takes the prefix but
    --slice's `i:j`, which a CI step reads whole."""
    mode = argv[0] if argv else ""
    if mode not in ("--slice", "--comment-ids", "--comment-commits", "--collect", "--render"):
        raise Unreadable(f"no mode {mode!r}: --slice, --comment-ids, --comment-commits, --collect or --render")
    args = _parser(mode).parse_args(list(argv[1:]))
    if mode == "--render":
        write_atomically(args.out, render(parse_sidecar(_read(args.sidecar))))
        return [], 0
    if mode == "--collect":
        findings = collect_mode(repo, args.base, args.head, args.results, args.rows, args.proof_build)
        return [PREFIX + line for line in findings], 1 if findings else 0
    if mode == "--comment-commits":
        findings, skipped = comment_commit_findings(repo, args.base, args.head, args.astequal)
        n = len(range_shas(repo, args.base, args.head))
        summary = f"comment-commits: {n - len(skipped)} proven, {len(skipped)} skipped ({'; '.join(skipped)})"
        return [PREFIX + line for line in [*findings, summary]], 1 if findings else 0
    if mode == "--slice":
        m = SLICE.fullmatch(args.slice)
        if m is None or int(m[1]) > int(m[2]):
            raise Unreadable(f"--slice {args.slice}: not <k>/<N> with 1 <= k <= N")
        i, j = slice_bounds(int(m[1]), int(m[2]), len(range_shas(repo, args.base, args.head)))
        return [f"{i}:{j}"], 0
    record = None
    if args.since is not None:
        with open(args.since, encoding="utf-8") as f:
            record = f.read()
    printed, reviewed = comment_ids_report(repo, args.head, record)
    count = f"{len(printed)} history ids in test comments, {reviewed} reviewed before (report only)"
    return [PREFIX + line for line in [*printed, count]], 0


def main(argv: Sequence[str]) -> int:
    """The repository under test is the working directory."""
    signal.signal(signal.SIGCHLD, signal.SIG_DFL)
    term.install()
    try:
        lines, code = run_mode(argv, os.getcwd())
    except Unreadable as e:
        print(f"{PREFIX}error: {e}", flush=True)
        return 2
    except BaseException as e:  # every other failure, a stop included, is exit 2 with its reason, never exit 1
        print(f"{PREFIX}error: internal error: {type(e).__name__}: {e}", flush=True)
        raise SystemExit(2) from e
    for line in lines:
        print(line)
    sys.stdout.flush()
    return code


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
