"""The nightly nets row and the T2 nets-anchors row: gate/nets.json, every guard test's net, each a plant its test
must catch. This part is the loader: gate/nets.json's nets and retirements, every refusal named as
`nets.json: <message>`.

The loader is pure: no git, no build. The `from` format and the anchors themselves are checked later, by the
nets-anchors row (anchors).
"""

import ast
import dataclasses
import json
import math
import os
import re
import subprocess
import sys
import tempfile
import time
import unicodedata
from collections.abc import Callable, Mapping, Sequence

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))

from gate.bench import mutate
from gate.runner import rows

PATH = "gate/nets.json"
TOP_KEYS = frozenset({"schema", "nets", "retired"})
REQUIRED = frozenset({"id", "from", "timeout", "expect", "guards"})
OWN_KEYS = REQUIRED | {"reanchored"}
NET_KEYS = OWN_KEYS | mutate.MUTATION_KEYS | mutate.TARGET_KEYS | {"pkg"}
RETIRED_KEYS = frozenset({"from", "reason"})
EXPECTS = ("caught", "passes")


class LoadError(Exception):
    """gate/nets.json refused; the message starts `nets.json: `."""


@dataclasses.dataclass(frozen=True)
class Net:
    id: str
    source: str  # the "from" key
    spec: dict[str, str]  # spec_of(net): exactly mutate's plain keys, for mutate.entry(spec, timeout)
    timeout: str  # a Go duration string
    expect: str  # "caught" | "passes"
    guards: str
    reanchored: bool  # the optional "reanchored": true; False when absent


@dataclasses.dataclass(frozen=True)
class Nets:
    nets: tuple[Net, ...]  # file order
    retired: tuple[tuple[str, str], ...]  # (from, reason), file order


def _refuse(message: str) -> LoadError:
    return LoadError(f"nets.json: {message}")


def _refuse_duplicates(pairs: list[tuple[str, object]]) -> dict[str, object]:
    out: dict[str, object] = {}
    for key, value in pairs:
        if key in out:
            raise _refuse(f"duplicate key {key!r}")
        out[key] = value
    return out


def _refuse_constant(name: str) -> None:
    raise _refuse(f"{name} is not JSON")


def _one_line(text: str) -> bool:
    """Non-empty, one line, no control character."""
    return bool(text) and len(text.splitlines()) == 1 and not any(unicodedata.category(c) == "Cc" for c in text)


def _token(text: str) -> bool:
    return bool(text) and text.isprintable() and not any(c.isspace() for c in text)


def spec_of(net: Mapping[str, object]) -> dict[str, str]:
    """The net minus its own keys: exactly mutate's plain keys, so mutate.entry(spec, timeout) checks it."""
    return {key: str(net[key]) for key in sorted(net) if key not in OWN_KEYS}


def _name(net: Mapping[str, object], index: int) -> str:
    return f"net {net['id']}" if isinstance(net.get("id"), str) else f"nets entry {index}"


def _keys(entry: Mapping[str, object], where: str, allowed: frozenset[str], required: frozenset[str]) -> None:
    if unknown := set(entry) - allowed:
        raise _refuse(f"{where}: unknown keys {sorted(unknown)}")
    if missing := required - set(entry):
        raise _refuse(f"{where}: missing {sorted(missing)}")


def _strings(entry: Mapping[str, object], where: str) -> None:
    for key in sorted(entry):
        if key != "reanchored" and type(entry[key]) is not str:
            raise _refuse(f"{where}: {key} must be a string")


def _values(net: Mapping[str, object], where: str) -> None:
    if net["expect"] not in EXPECTS:
        raise _refuse(f"{where}: expect must be caught or passes")
    try:
        mutate.seconds(str(net["timeout"]), "timeout")
    except mutate.Refused as e:
        raise _refuse(f"{where}: {e}") from None
    if "reanchored" in net and net["reanchored"] is not True:
        raise _refuse(f"{where}: reanchored must be true when present")


def _mutation_and_target(net: Mapping[str, object], where: str) -> None:
    triple = mutate.TRIPLE & set(net)
    if not (triple == mutate.TRIPLE and "patch" not in net) and not (not triple and "patch" in net):
        raise _refuse(f"{where}: the mutation is file, find and replace, or patch")
    try:
        mutate.target(net.get("test"), net.get("subtest"), net.get("py"))
    except mutate.Refused as e:
        raise _refuse(f"{where}: {e}") from None
    if "pkg" in net and "py" in net:
        raise _refuse(f"{where}: pkg names a Go package: not with py")


def parse(text: str) -> Nets:
    """gate/nets.json's text, checked rule by rule in the order below, stopping at the first refusal."""
    try:
        doc = json.loads(text, object_pairs_hook=_refuse_duplicates, parse_constant=_refuse_constant)
    except json.JSONDecodeError as e:
        raise _refuse(f"not UTF-8 JSON: {e}") from None
    if not isinstance(doc, dict) or doc.keys() != TOP_KEYS:
        raise _refuse("the top level must be an object with exactly schema, nets, retired")
    if type(doc["schema"]) is not int or doc["schema"] != 1:
        raise _refuse("schema must be 1")
    for key in ("nets", "retired"):
        if not isinstance(doc[key], list):
            raise _refuse(f"{key} must be a list")
    ns: list[dict[str, object]] = doc["nets"]
    rs: list[dict[str, object]] = doc["retired"]
    for key, entries in (("nets", ns), ("retired", rs)):
        for i, entry in enumerate(entries):
            if not isinstance(entry, dict):
                raise _refuse(f"{key} entry {i} is not an object")
    for i, net in enumerate(ns):
        _keys(net, _name(net, i), NET_KEYS, REQUIRED)
    for i, r in enumerate(rs):
        _keys(r, f"retired entry {i}", RETIRED_KEYS, RETIRED_KEYS)
    for net in ns:
        _strings(net, f"net {net['id']}")
    for i, r in enumerate(rs):
        _strings(r, f"retired entry {i}")
    for net in ns:
        _values(net, f"net {net['id']}")
    for net in ns:
        _mutation_and_target(net, f"net {net['id']}")
    ids: set[str] = set()
    for net in ns:
        id_ = str(net["id"])
        if id_ in ids:
            raise _refuse(f"net {id_}: the id is not unique")
        if not _token(id_):
            raise _refuse(f"net {id_!r}: the id is not one printable token")
        ids.add(id_)
    froms: set[str] = set()
    for entry in (*ns, *rs):
        source = str(entry["from"])
        if source in froms:
            raise _refuse(f"{source}: named twice")
        froms.add(source)
    for r in rs:
        if not _one_line(str(r["reason"])):
            raise _refuse(f"retired {r['from']}: no reason")
    for net in ns:
        if not _one_line(str(net["guards"])):
            raise _refuse(f"net {net['id']}: guards must be one line")
    return Nets(
        nets=tuple(
            Net(
                id=str(net["id"]),
                source=str(net["from"]),
                spec=spec_of(net),
                timeout=str(net["timeout"]),
                expect=str(net["expect"]),
                guards=str(net["guards"]),
                reanchored=net.get("reanchored") is True,
            )
            for net in ns
        ),
        retired=tuple((str(r["from"]), str(r["reason"])) for r in rs),
    )


def load(path: str = PATH) -> Nets:
    """Reads gate/nets.json's bytes, decodes UTF-8 and parses them."""
    try:
        with open(path, "rb") as f:
            data = f.read()
    except OSError as e:
        raise _refuse(f"cannot read {path}: {e.strerror}") from None
    try:
        text = data.decode("utf-8")
    except UnicodeDecodeError as e:
        raise _refuse(f"not UTF-8 JSON: {e}") from None
    return parse(text)


# The judge's pure half: every control and plant outcome to its verdict, and the exact lines the run prints.

VERDICTS = (
    "caught",
    "passes",
    "escaped",
    "tolerance failed",
    "unjudged",
    "stale",
    "broken",
    "timeout",
    "invalid",
    "not run",
)
PASSING = frozenset({"caught", "passes"})
# The verdicts that judged a net's test: the summary counts them; GATE_COVERED is 1 when any net got one.
COVERING = frozenset({"caught", "passes", "escaped", "tolerance failed"})
SUMMARY_ORDER = (
    "caught",
    "passes",
    "escaped",
    "tolerance failed",
    "unjudged",
    "stale",
    "timeout",
    "invalid",
    "not run",
    "broken",
)
_PLANT = {  # plant outcome -> (verdict under expect "caught", verdict under expect "passes")
    "red": ("caught", "tolerance failed"),
    "green": ("escaped", "passes"),
    "timeout": ("timeout", "timeout"),
    "invalid": ("invalid", "invalid"),
}


@dataclasses.dataclass(frozen=True)
class Verdict:
    word: str  # one of VERDICTS
    passed: bool  # word in PASSING


def _verdict(word: str) -> Verdict:
    return Verdict(word, word in PASSING)


def judge(control: str | None, plant: str | None, expect: str, stale: str = "") -> Verdict:
    """control and plant are mutate outcomes ("red", "green", "timeout", "invalid": mutate.OUTCOMES) or None (not run).

    An unknown outcome or expect raises ValueError: a programming error, not a verdict.
    """
    for name, outcome in (("control", control), ("plant", plant)):
        if outcome is not None and outcome not in mutate.OUTCOMES:
            raise ValueError(f"judge: unknown {name} outcome {outcome!r}")
    if expect not in EXPECTS:
        raise ValueError(f"judge: unknown expect {expect!r}")
    if stale:
        return _verdict("stale")
    if control is None:
        return _verdict("not run")
    if control != "green":
        return _verdict("unjudged")
    if plant is None:
        return _verdict("not run")
    return _verdict(_PLANT[plant][EXPECTS.index(expect)])


def target_name(e: mutate.Entry) -> str:
    """`./<pkg> <test>[/<subtest levels joined by />]` for Go (e.new.full), `<py>` for Python (e.new.py)."""
    if e.new.py:
        return e.new.py
    return f"./{e.pkg} {e.new.full}"


def control_reason(target: str, control: str, timeout: str) -> str:
    """The unjudged line's message for a control that is not green."""
    match control:
        case "red":
            return f"{target} fails without its plant"
        case "timeout":
            return f"{target} ran past {timeout} without its plant"
        case "invalid":
            return (
                f"{target} is invalid without its plant "
                "(no run, a skip, a build failure, or a subtest probe not counting one)"
            )
    raise ValueError(f"control_reason: no reason for control outcome {control!r}")


def line(
    net_id: str, word: str, target: str, source: str, timeout: str, wall_s: float | None, message: str = ""
) -> str:
    """The exact net line for a verdict: `net <id> <word>`, then the verdict's wall time or its reason."""
    head = f"net {net_id} {word}"
    match word:
        case "caught" | "passes":
            if wall_s is None:
                raise ValueError(f"line: {word} needs a wall time")
            return f"{head} ({wall_s:.1f} s)"
        case "escaped":
            return f"{head}: {target} passes with its plant from {source}"
        case "tolerance failed":
            return f"{head}: {target} fails with its plant from {source}"
        case "timeout":
            return f"{head}: {target} ran past {timeout} with its plant"
        case "invalid":
            return f"{head}: {target} is invalid with its plant (a build or import failure, a skip, or no run)"
        case "stale" | "broken" | "not run" | "unjudged":
            return f"{head}: {message}"
    raise ValueError(f"line: unknown verdict {word!r}")


def summary(counts: Mapping[str, int], wall_s: float) -> str:
    """The run's summary line: every verdict word in SUMMARY_ORDER, zeros included; wall with one decimal."""
    words = ", ".join(f"{word} {counts.get(word, 0)}" for word in SUMMARY_ORDER)
    return f"nets: {words}; wall {wall_s:.1f} s"


def covered(counts: Mapping[str, int]) -> int:
    """The nets whose plant run gave a verdict on the test; list_covered reads it."""
    return sum(counts.get(word, 0) for word in sorted(COVERING))


def list_covered(counts: Mapping[str, int]) -> int:
    """GATE_COVERED for --judge: 1 when at least one net got a covering verdict, else 0.

    It counts the list files judged, as lawdelta does: verdict.py fails a row whose covered count differs from its
    expected scope's file count, and the nets rows' scope is gate/nets.json alone, one file.
    """
    return 1 if covered(counts) >= 1 else 0


# The T2 nets-anchors row: static checks on the working tree, no build, no worktree, no go command.

_TEST_FUNC = re.compile(r"^func\s+(Test(?:[^\Wa-z]\w*)?)\s*\(\s*\w+\s+\*\s*\w+\.T\s*\)", re.M)


def tracked_files(root: str) -> frozenset[str]:
    """One `git ls-files -z` at the repo root: every tracked path, repo-relative."""
    with tempfile.TemporaryFile() as out, tempfile.TemporaryFile() as err:
        done = subprocess.run(
            ["git", "ls-files", "-z"],
            cwd=root,
            stdin=subprocess.DEVNULL,
            stdout=out,
            stderr=err,
            start_new_session=True,
        )
        out.seek(0)
        data = out.read()
        if done.returncode != 0:
            err.seek(0)
            raise mutate.Internal(
                f"git ls-files exited {done.returncode}: {err.read().decode('utf-8', 'replace').strip()}"
            )
    return frozenset(item.decode("utf-8", errors="surrogateescape") for item in data.split(b"\0") if item)


class Untracked(mutate.Stale):
    """reader's signal that a path is not tracked: check 2 stales the net on it before any placing."""


def reader(root: str, tracked: frozenset[str]) -> Callable[[str, str], str]:
    """mutate.changes_from's reader on the working tree: base_text's messages, no git per file and no HEAD check, so an
    uncommitted edit that stales a net shows as stale."""

    def read(path: str, label: str) -> str:
        if path not in tracked:
            raise Untracked(f"{path} is not tracked")
        full = os.path.join(root, path)
        if not os.path.isfile(full):
            raise mutate.Stale(f"{label or path} is not a regular file")
        with open(full, "rb") as f:
            return f.read().decode("utf-8", errors="surrogateescape")

    return read


def _paths(spec: Mapping[str, str]) -> list[str]:
    """The files the mutation names, in order: the triple's file, or every path parse_patch names."""
    if "patch" in spec:
        return [path for path, _ in mutate.parse_patch(spec["patch"])]
    return [spec["file"]]


def _go_tests(root: str, pkg: str) -> list[str]:
    """The text of every *_test.go directly in the package directory, by name."""
    directory = os.path.join(root, pkg)
    try:
        names = sorted(os.listdir(directory))
    except OSError:
        return []
    texts = []
    for name in names:
        full = os.path.join(directory, name)
        if name.endswith("_test.go") and os.path.isfile(full):
            with open(full, "rb") as f:
                texts.append(f.read().decode("utf-8", errors="surrogateescape"))
    return texts


def _go_check(spec: Mapping[str, str], root: str, first: str) -> str:
    """Checks 4 and 4b: the test declared, the subtest's path written; "" when both hold.

    go test splits a subtest name at / into levels, so a path comes from nested t.Run literals or from one literal
    holding a slash. Check 4b holds when, for some k >= 1, the first k levels joined by / appear as a Go string
    literal ("..." or `...`) in the package's _test.go files, as written or with go test's _ turned back into spaces.
    """
    pkg = mutate.pkg_of(spec) or "."
    texts = _go_tests(root, pkg)
    test = spec["test"]
    if not any(m[1] == test for text in texts for m in _TEST_FUNC.finditer(text)):
        return f"stale: {test} is declared in no _test.go file of ./{pkg}"
    if subtest := spec.get("subtest"):
        levels = subtest.split("/")
        prefixes = ["/".join(levels[:k]) for k in range(1, len(levels) + 1)]
        literals = [f"{q}{name}{q}" for p in prefixes for name in (p, p.replace("_", " ")) for q in ('"', "`")]
        if not any(lit in text for text in texts for lit in literals):
            return f"stale: subtest {levels[0]} is written in no _test.go file of ./{pkg}"
    return ""


def _module(root: str, parts: list[str]) -> tuple[ast.Module | None, list[str]]:
    """The longest prefix a/b/c of parts with <root>/a/b/c.py a file, parsed, and the rest; (None, parts) if none."""
    for n in range(len(parts), 0, -1):
        path = os.path.join(root, *parts[:n]) + ".py"
        if os.path.isfile(path):
            try:
                with open(path, "rb") as f:
                    return ast.parse(f.read(), filename=path), parts[n:]
            except SyntaxError, ValueError:
                return None, parts
    return None, parts


def _class(tree: ast.Module, name: str) -> ast.ClassDef | None:
    for node in tree.body:
        if isinstance(node, ast.ClassDef) and node.name == name:
            return node
    return None


def _members(cls: ast.ClassDef) -> set[str]:
    names: set[str] = set()
    for node in cls.body:
        match node:
            case ast.FunctionDef() | ast.AsyncFunctionDef():
                names.add(node.name)
            case ast.Assign():
                names.update(t.id for t in node.targets if isinstance(t, ast.Name))
            case ast.AnnAssign(target=ast.Name(id=ident)):
                names.add(ident)
    return names


def _imported(tree: ast.Module, name: str) -> tuple[str, str] | None:
    """(M, original name) for a top-level `from M import Base [as name]`."""
    for node in tree.body:
        if isinstance(node, ast.ImportFrom) and node.module and node.level == 0:
            for alias in node.names:
                if (alias.asname or alias.name) == name:
                    return node.module, alias.name
    return None


def _has(root: str, tree: ast.Module, cls: ast.ClassDef, name: str, seen: set[int], followed: bool) -> bool:
    """name is a member of cls, or of a base: a plain Name defined at the top level of the same module (transitively),
    or imported by `from M import Base` (followed once)."""
    if name in _members(cls):
        return True
    seen.add(id(cls))
    for base in cls.bases:
        if not isinstance(base, ast.Name):
            continue
        local = _class(tree, base.id)
        if local is not None:
            if id(local) not in seen and _has(root, tree, local, name, seen, followed):
                return True
            continue
        if followed or (source := _imported(tree, base.id)) is None:
            continue
        other, rest = _module(root, source[0].split("."))
        if other is None or rest:
            continue
        far = _class(other, source[1])
        if far is not None and _has(root, other, far, name, seen, True):
            return True
    return False


def resolves(root: str, py: str) -> bool:
    """Check 5: a Python id, statically, with no import."""
    tree, rest = _module(root, py.split("."))
    if tree is None or not 1 <= len(rest) <= 2:
        return False
    cls = _class(tree, rest[0])
    if cls is None:
        return False
    return len(rest) == 1 or _has(root, tree, cls, rest[1], set(), False)


def _check(net: Net, root: str, read: Callable[[str, str], str]) -> str:
    """The first failing check of checks 2-5 for one net: "stale: ..." or "broken: ...", "" when all hold."""
    spec = net.spec
    try:
        paths = _paths(spec)
        for path in paths:
            read(path, "")  # check 2: a path not tracked is stale before any placing
    except Untracked as e:
        return f"stale: {e}"
    except mutate.Stale:
        pass
    except mutate.Refused as e:
        return f"broken: {e}"
    try:
        mutate.changes_from(spec, read)  # check 3: the rule entry runs at night, on the working tree
    except mutate.Stale as e:
        return f"stale: {e}"
    except mutate.Refused as e:
        return f"broken: {e}"
    if "test" in spec:
        return _go_check(spec, root, paths[0])
    if not resolves(root, spec["py"]):
        return f"stale: {spec['py']} does not resolve"
    return ""


PLANT_ROOT = "docs/sprints"
NON_PLANTS = frozenset({"commit-map.json", "naming-prototype.json", "survey-index.json"})
MUTATION = ("file", "find", "replace", "patch")
# The top-level keys of a body-change plant file (the test ledger reads it); the nets walk leaves such a file out.
BODY_CHANGE_KEYS = ["plants", "schema"]


def _text(full: str, rel: str) -> str:
    with open(full, "rb") as f:
        data = f.read()
    try:
        return data.decode("utf-8")
    except UnicodeDecodeError as e:
        raise mutate.Internal(f"{rel}: not UTF-8: {e}") from None


def _scan(root: str) -> tuple[dict[str, dict | str], list[tuple[str, str]]]:
    """Every docs/sprints/*-plants/ entry by name, and (path, line) for each batch that is not a JSON list. A
    body-change plant file (an object of exactly "schema" and "plants") is not a batch: it gives no entry and no
    refusal."""
    base = os.path.join(root, PLANT_ROOT)
    if not os.path.isdir(base):
        return {}, []
    entries: dict[str, dict | str] = {}
    refused: list[tuple[str, str]] = []
    for d in sorted(os.listdir(base)):
        if not d.endswith("-plants") or not os.path.isdir(os.path.join(base, d)):
            continue
        for name in sorted(os.listdir(os.path.join(base, d))):
            rel = f"{PLANT_ROOT}/{d}/{name}"
            full = os.path.join(root, rel)
            if not os.path.isfile(full):
                continue
            if name.endswith(".diff"):
                entries[rel] = _text(full, rel)
            elif name.endswith(".json") and name not in NON_PLANTS:
                try:
                    batch = json.loads(_text(full, rel))
                except json.JSONDecodeError as e:
                    raise mutate.Internal(f"{rel}: not UTF-8 JSON: {e}") from None
                if isinstance(batch, dict) and sorted(batch) == BODY_CHANGE_KEYS:
                    continue
                if not isinstance(batch, list):
                    refused.append((rel, f"plants {rel}: not a batch (a JSON list)"))
                    continue
                for i, entry in enumerate(batch):
                    entries[f"{rel}#{i}"] = entry
    return dict(sorted(entries.items())), refused


def plants(root: str) -> dict[str, dict | str]:
    """Every plant-directory entry name to its object, or to a .diff's text; sorted by name."""
    return _scan(root)[0]


def _kind(entry: object) -> str:
    """ "plant", "control" or "" (neither)."""
    if isinstance(entry, str):
        return "plant"
    if isinstance(entry, dict):
        if entry.get("control") is True:
            return "control"
        if ("find" in entry or "patch" in entry) and "control" not in entry:
            return "plant"
    return ""


def _mutation(entry: Mapping[str, object] | str) -> dict[str, object]:
    if isinstance(entry, str):
        return {"patch": entry}
    return {key: entry[key] for key in MUTATION if key in entry}


def _source(net: Net, entries: Mapping[str, dict | str]) -> str:
    """Checks 7 and 8 for one net: ": ..." for its first failure, "" when both hold."""
    if net.source not in entries:
        return f": from {net.source} names no plant"
    entry = entries[net.source]
    if _kind(entry) == "control":
        return f": from {net.source} is a control, not a plant"
    if not net.reanchored and _mutation(net.spec) != _mutation(entry):
        return f": its mutation differs from {net.source}'s and it is not marked reanchored"
    return ""


def anchors(nets: Nets, root: str) -> list[str]:
    """The anchors row's failure lines: one per net in nets.json order (checks 7, 8, then 2-5, the first failing
    deciding), one per failing retirement in file order, then the inflow (check 6) sorted by from."""
    read = reader(root, tracked_files(root))
    entries, refused = _scan(root)
    lines = []
    for net in nets.nets:
        if message := _source(net, entries):
            lines.append(f"net {net.id}{message}")
        elif message := _check(net, root, read):
            lines.append(f"net {net.id} {message}")
    for source, _ in nets.retired:
        if source not in entries:
            lines.append(f"retired {source}: names no entry")
    named = {net.source for net in nets.nets} | {source for source, _ in nets.retired}
    inflow = list(refused)
    for name, entry in entries.items():
        if not _kind(entry):
            inflow.append((name, f"plants {name}: neither a plant nor a control"))
        elif name not in named:
            inflow.append((name, f"plants {name}: neither a net nor retired"))
    lines.extend(text for _, text in sorted(inflow))
    return lines


_STALE = re.compile(r"^net \S+ (?:stale|broken): ")


# The nightly loop: one control per target at its nets' largest timeout, then each net's plant, one run at a
# time, the budget naming every net it cannot run.

ARGS = mutate.run_args()
SETUP_S = 30.0  # worktree reset and the shim, per run
USAGE = "error: usage: nets.py --anchors | --judge --budget <seconds>"


def need(e: mutate.Entry, timeout: str) -> float:
    """need_of(timeout, whether the entry's target is a subtest)."""
    return need_of(timeout, bool(e.new.levels))


def need_of(timeout: str, subtest: bool) -> float:
    """seconds(timeout) + mutate.WALL_EXTRA_S + SETUP_S; for a subtest target 2 * (t + WALL_EXTRA_S) + SETUP_S
    (run_go probes, then runs). It reads no git and no file: a net alone gives both arguments."""
    t = mutate.seconds(timeout, "timeout")
    if subtest:
        return 2 * (t + mutate.WALL_EXTRA_S) + SETUP_S
    return t + mutate.WALL_EXTRA_S + SETUP_S


def _target_key(e: mutate.Entry) -> tuple[str, ...]:
    if e.new.py:
        return ("py", e.new.py)
    return ("go", e.pkg, e.new.test, *e.new.levels)


def targets(entries: Sequence[tuple[Net, mutate.Entry]]) -> list[list[tuple[Net, mutate.Entry]]]:
    """Group by target, (pkg, test, subtest levels) for Go and py for Python, in nets.json order of each target's
    first net."""
    groups: dict[tuple[str, ...], list[tuple[Net, mutate.Entry]]] = {}
    for net, e in entries:
        groups.setdefault(_target_key(e), []).append((net, e))
    return list(groups.values())


def _compile_check(
    live: list[tuple[Net, mutate.Entry]],
    verdict: Callable[[str, str], None],
    head: str,
    trees: object,
) -> list[tuple[Net, mutate.Entry]]:
    """The check_compiled step, before any run: one go list per package of the Go nets with a plant, in order of first
    appearance; a plant the test build never compiles is stale, a package that does not list leaves its nets
    unjudged. Returns the nets still to run, in their order. mutate.Internal propagates."""
    pkgs: dict[str, list[tuple[Net, mutate.Entry]]] = {}
    for net, e in live:
        if not e.new.py and e.changes:
            pkgs.setdefault(e.pkg, []).append((net, e))
    done: set[str] = set()
    for pkg, group in pkgs.items():
        try:
            mutate.check_compiled([e for _, e in group], False, trees, head, False)
            continue
        except mutate.Stale:
            pass
        except mutate.Refused as err:
            for net, e in group:
                why = f"./{pkg} does not list: {err}"
                verdict(line(net.id, "unjudged", "", net.source, e.timeout, None, why), "unjudged")
                done.add(net.id)
            continue
        for net, e in group:
            try:
                mutate.check_compiled([e], False, trees, head, False)
            except mutate.Stale as err:
                verdict(line(net.id, "stale", "", net.source, e.timeout, None, str(err)), "stale")
                done.add(net.id)
            except mutate.Refused as err:
                why = f"./{pkg} does not list: {err}"
                verdict(line(net.id, "unjudged", "", net.source, e.timeout, None, why), "unjudged")
                done.add(net.id)
    return [(net, e) for net, e in live if net.id not in done]


def judge_all(
    nets: Nets,
    budget_s: float,
    out: Callable[[str], None],
    *,
    run: Callable[..., tuple[str, object, list[str]]] = mutate.run_one,
    clock: Callable[[], float] = time.monotonic,
    head: str,
    trees: object,
    scratch: str,
) -> tuple[dict[str, int], list[str]]:
    """Every net's verdict: (counts per word, the failed lines)."""
    deadline = clock() + budget_s
    counts: dict[str, int] = {}
    failed: list[str] = []

    def verdict(text: str, word: str, extra: Sequence[str] = ()) -> None:
        counts[word] = counts.get(word, 0) + 1
        out(text)
        for detail in extra:
            out(f"  {detail}")
        if word not in PASSING:
            failed.append(text)

    def short(needed: float) -> str:
        """The not-run message when a run of `needed` seconds does not fit the budget, else ""."""
        now = clock()
        if now + needed <= deadline:
            return ""
        return f"the budget ran out ({max(0.0, deadline - now):.0f} s left, {needed:.0f} s needed)"

    live: list[tuple[Net, mutate.Entry]] = []
    for net in nets.nets:
        try:
            live.append((net, mutate.entry(net.spec, net.timeout)))
        except mutate.Stale as err:
            verdict(line(net.id, "stale", "", net.source, net.timeout, None, str(err)), "stale")
        except mutate.Dirty:
            raise
        except mutate.Refused as err:
            verdict(line(net.id, "broken", "", net.source, net.timeout, None, str(err)), "broken")
    live = _compile_check(live, verdict, head, trees)
    stopped = ""
    for group in targets(live):
        name = target_name(group[0][1])
        if not stopped:
            ctl_timeout = max((e.timeout for _, e in group), key=lambda t: mutate.seconds(t, "timeout"))
            # The control runs at its nets' largest timeout, never group[0]'s own. changes=() runs the control as
            # mutate's own control entries run: Worktrees.at(head, ()) checks out clean HEAD and makes no commit, so
            # the control needs no empty commit.
            ctl = dataclasses.replace(group[0][1], changes=(), timeout=ctl_timeout)
            stopped = short(need(ctl, ctl_timeout))
        if stopped:
            for net, e in group:
                verdict(line(net.id, "not run", name, net.source, e.timeout, None, stopped), "not run")
            continue
        begun = clock()
        control, result, notes = run(ctl, ARGS, scratch, trees, head)
        out(f"control {name}: {control} ({clock() - begun:.1f} s)")
        if control != "green":
            reason = control_reason(name, control, ctl_timeout)
            for i, (net, e) in enumerate(group):
                extra = mutate.details(control, result, notes) if i == 0 else ()
                verdict(line(net.id, "unjudged", name, net.source, e.timeout, None, reason), "unjudged", extra)
            continue
        for net, e in group:
            stopped = stopped or short(need(e, e.timeout))
            if stopped:
                verdict(line(net.id, "not run", name, net.source, e.timeout, None, stopped), "not run")
                continue
            begun = clock()
            plant, result, notes = run(e, ARGS, scratch, trees, head)
            wall = clock() - begun
            word = judge(control, plant, net.expect).word
            extra = mutate.details(plant, result, notes) if plant == "invalid" else ()
            verdict(line(net.id, word, name, net.source, e.timeout, wall), word, extra)
    return counts, failed


def _budget(argv: list[str]) -> float | None:
    if len(argv) != 3 or argv[:2] != ["--judge", "--budget"]:
        return None
    try:
        budget = float(argv[2])
    except ValueError:
        return None
    return budget if math.isfinite(budget) and budget > 0 else None


def _anchors_main(clock: Callable[[], int]) -> int:
    try:
        loaded = load()
    except LoadError as e:
        print(f"error: refused: {e}", flush=True)
        return 2
    begun = clock()
    try:
        lines = anchors(loaded, os.getcwd())
        count = len(plants(os.getcwd()))
    except (mutate.Internal, OSError) as e:
        print(f"error: internal: {e}", flush=True)
        return 2
    wall = (clock() - begun) / 1e9
    stale = sum(1 for text in lines if _STALE.match(text))
    print(
        f"nets-anchors: {len(loaded.nets)} nets, {len(loaded.retired)} retired, {count} plants, {stale} stale; "
        f"{wall:.2f} s",
        flush=True,
    )
    rows.covered(1 if loaded.nets else 0)  # the one list judged, as lawdelta; an empty list judges nothing
    return rows.finish(lines)


def _judge_main(row_dir: str, budget_s: float, clock: Callable[[], int]) -> int:
    try:
        loaded = load()
    except LoadError as e:
        print(f"error: refused: {e}", flush=True)
        return 2
    begun = clock()
    try:
        head = mutate.head_commit()
        print(f"nets: {len(loaded.nets)} live, {len(loaded.retired)} retired, head {head}, budget {budget_s:g} s")
        for text in mutate.record(head, python=any("py" in net.spec for net in loaded.nets)):
            print(text, flush=True)
        with open(os.path.join(row_dir, "verdicts.txt"), "a", encoding="utf-8", buffering=1) as sink:

            def out(text: str) -> None:
                print(text, flush=True)
                sink.write(f"{text}\n")

            with tempfile.TemporaryDirectory(prefix="nets-") as scratch, mutate.Worktrees() as trees:
                counts, failed = judge_all(loaded, budget_s, out, head=head, trees=trees, scratch=scratch)
    except mutate.Dirty as e:
        print(f"error: refused: {e}: every net runs at HEAD, so commit first", flush=True)
        return 2
    except (mutate.Internal, OSError) as e:
        print(f"error: internal: {e}", flush=True)
        return 2
    print(summary(counts, (clock() - begun) / 1e9), flush=True)
    rows.covered(list_covered(counts))
    return rows.finish(failed)


def main(argv: list[str], clock: Callable[[], int] = time.monotonic_ns) -> int:
    row_dir = rows.start()
    if argv[1:] == ["--anchors"]:
        return _anchors_main(clock)
    budget_s = _budget(argv[1:])
    if budget_s is None:
        print(USAGE, flush=True)
        return 2
    return _judge_main(row_dir, budget_s, clock)


if __name__ == "__main__":
    sys.exit(main(sys.argv))
