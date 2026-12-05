"""The test ledger: the sidecar, its view, the maps and every commit of a range agree.

    python3.15 -I -B <proof-worktree>/gate/bench/testledger.py --slice <k>/<N> <base> <head>

run with the repository under test as the working directory. Pure checks over parsed inputs, and an adapter of git.
Exit 0 all hold; 1 one finding per line; 2 an input it cannot read (sidecar, map, plant file, slice result, a Go
proof line) or a git, worktree or tool failure. Every line starts `testledger: `.
"""

import argparse
import collections
import dataclasses
import json
import os
import re
import signal
import sys
from collections.abc import Collection, Mapping, Sequence

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))

from gate import term
from gate.bench import gorun

GIT_TIMEOUT_S = 60.0
SLICE = re.compile(r"([1-9][0-9]*)/([1-9][0-9]*)")
PREFIX = "testledger: "
SIDECAR = "docs/sprints/s1-1c-13-tests.json"
TABLE = "docs/sprints/s1-1c-13-tests.md"
TOPICS = "gate/testtopics.json"
MAPS = "docs/sprints/s1-1c-13-renames/"
PLANTS = "docs/sprints/s1-1c-13-plants/"
# The history set: git pathspecs of the files that record the past; a leftover there is never a finding.
HISTORY = (
    ":(glob)docs/sprints/s[0-9]*.md",
    ":(glob)docs/sprints/s[0-9]*.json",
    ":(glob)docs/sprints/s[0-9]*/**",
    "docs/sprints/history.md",
    "docs/sprints/decisions.md",
    ":(glob)docs/reviews/**",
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
    return tuple(t["word"] for t in top["topics"])


# Go test files every directory may hold, whatever its production files.
GO_FIXED_NAMES = frozenset({"helpers", "helpers_internal", "main", "doc", "example"})
DRIVERS = "gate/proofs/drivers"


def _prefixes(stem: str) -> list[tuple[str, str]]:
    """Each split of a snake_case name into a leading name and the free words after it."""
    words = stem.split("_")
    return [("_".join(words[:k]), "_".join(words[k:])) for k in range(1, len(words) + 1)]


def name_faults(tracked: Sequence[str], topics: Collection[str], registry_rows: Collection[str]) -> list[str]:
    """Check 8's naming rule, the loose reading: a test file's name starts with a module of its package (Go: a file of
    its directory), a listed topic or, for a proof driver, a registry row id (its dashes dropped or made underscores);
    any words after it are free (a driver's leading words, joined, spell the row id with its dashes dropped:
    racestress_root for race-stress-root). Go also allows helpers, helpers_internal, main, doc and example; a Python
    `test_<sub>_…` with <sub> a sub-package needs a module of it next; support modules beside a test count as modules,
    and a support_<topic>.py needs its topic listed. Files under a testdata directory are data."""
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
            files_here = {b for b in files_here if not b.endswith("_test")}
            if stem not in GO_FIXED_NAMES and not any(p in files_here or p in topics for p, _ in _prefixes(stem)):
                faults.append(f"name {path}: {stem} names no file of its directory and no listed topic")
        elif base.startswith("support_") and base.endswith(".py"):
            stem = base.removeprefix("support_").removesuffix(".py")
            if not any(p in topics for p, _ in _prefixes(stem)):
                faults.append(f"name {path}: {stem} is no listed topic")
        elif base.startswith("test_") and base.endswith(".py"):
            stem = base.removeprefix("test_").removesuffix(".py")
            if directory == DRIVERS:
                if not any(p.replace("_", "") in rows or p in topics for p, _ in _prefixes(stem)):
                    faults.append(f"name {path}: {stem} names no registry row and no listed topic")
                continue
            pkg = directory.removesuffix("/tests") if directory.endswith("/tests") else directory
            if not _python_named(stem, pkg, directory, in_dir, subdirs, topics):
                faults.append(f"name {path}: {stem} names no module of {pkg} and no listed topic")
    return faults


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
    subs = subdirs.get(pkg, set()) - {"tests"}
    for name, rest in _prefixes(stem):
        if name in modules or name in topics:
            return True
        if name in subs:
            inner = _modules(f"{pkg}/{name}" if pkg else name, in_dir)
            if not rest or any(p in inner for p, _ in _prefixes(rest)):
                return True
    return False


def range_shas(repo: str, base: str, head: str) -> list[str]:
    """The commits of <base>..<head>, indexed 0 … n-1 in first-parent order, oldest first."""
    argv = ["git", "rev-list", "--reverse", "--first-parent", f"{base}..{head}"]
    result = gorun.run(argv, cwd=repo, timeout_s=GIT_TIMEOUT_S)
    if result.exit != 0 or result.timed_out:
        first = (result.stderr.strip().splitlines() or ["killed by the wall clock" if result.timed_out else ""])[0]
        raise Unreadable(f"git rev-list {base}..{head}: exit {result.exit}: {first}")
    return result.stdout.split()


def main(argv: Sequence[str]) -> int:
    """The repository under test is the working directory."""
    signal.signal(signal.SIGCHLD, signal.SIG_DFL)
    term.install()
    try:
        ap = argparse.ArgumentParser(prog="testledger.py", exit_on_error=False)
        ap.add_argument("--slice", required=True)
        ap.add_argument("base")
        ap.add_argument("head")
        args = ap.parse_args(list(argv))
        m = SLICE.fullmatch(args.slice)
        if m is None or int(m[1]) > int(m[2]):
            raise Unreadable(f"--slice {args.slice}: not <k>/<N> with 1 <= k <= N")
        i, j = slice_bounds(int(m[1]), int(m[2]), len(range_shas(os.getcwd(), args.base, args.head)))
    except Unreadable as e:
        print(f"{PREFIX}error: {e}", flush=True)
        return 2
    except BaseException as e:  # every other failure, a stop included, is exit 2 with its reason, never exit 1
        print(f"{PREFIX}error: internal error: {type(e).__name__}: {e}", flush=True)
        raise SystemExit(2) from e
    print(f"{i}:{j}", flush=True)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
