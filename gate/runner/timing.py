"""The timing list: which Go tests the nightly load row runs and which Python ids the stress row runs (S1.1c-11 S5).

gate/timing.json is a law file, loaded strictly before anything runs. Its format:

    {"schema": 1,
     "go": [{"pkg": "internal/playback", "test": "TestLiveEqualsReplay", "count": 3, "timeout_s": 1200}],
     "py": [{"id": "gate.runner.tests.test_clock.RealTimers", "runs": 20}]}

A go entry names a repo-relative package directory (no leading "./", no trailing "/", no empty segment,
no "..." pattern),
a top-level Go test name, the go test -count for it and timeout_s, its own cap in seconds (load.py gives the
entry go test -timeout min(timeout_s, time left less 60 s), so one hung entry cannot spend the whole wall).
A py entry names a dotted unittest id (a module,
a class or a method) and its stress runs. Both tuples keep file order.

Every refusal is a LoadError whose message starts "timing.json: ". Checks run in this order and stop at
the first refusal:
0. cannot read <path>: <strerror> (a missing file, a directory, no permission);
1. not UTF-8 JSON: <reason>; duplicate key <key!r>; <NaN|Infinity|-Infinity> is not JSON;
2. the top level must be an object with exactly schema, go, py; schema must be 1 (a bool is not an
   integer); go must be a list, py must be a list;
3. <go|py> entry <i> is not an object (i is 0-based);
4. <go|py> entry <i>: unknown keys [...], then missing [...], both sorted (go: pkg, test, count, timeout_s;
   py: id, runs);
5. go entry <i>: pkg <value!r> is not a repo-relative package directory (an empty segment, as in
   "internal//playback", is refused too);
6. go entry <i>: test <value!r> is not a top-level Go test name (^Test(?:[^\\Wa-z]\\w*)?$);
7. py entry <i>: id <value!r> is not a dotted unittest id (two or more identifier parts);
8. <go|py> entry <i>: count (runs) must be a positive integer (a bool is refused); then go entry <i>: timeout_s
   must be a positive integer (a bool is refused);
9. go <pkg> <test>: listed twice; py <id>: listed twice;
10. py <longer id>: inside <shorter id>, listed too (one listed id is another's dotted prefix, as a.b and
    a.b.c: each test would run twice per run; a.b with a.bc is a string prefix only and is accepted).
    The first pair in file order of the inside id, then of the outer id, is named.
"""

import dataclasses
import json
import re

PATH = "gate/timing.json"
SCHEMA = 1
_TOP = frozenset({"schema", "go", "py"})
_GO_KEYS = frozenset({"pkg", "test", "count", "timeout_s"})
_PY_KEYS = frozenset({"id", "runs"})
_GO_TEST = re.compile(r"Test(?:[^\Wa-z]\w*)?")


class LoadError(Exception):
    """gate/timing.json is unreadable or breaks a load rule."""


@dataclasses.dataclass(frozen=True)
class GoTest:
    pkg: str
    test: str
    count: int
    timeout_s: int


@dataclasses.dataclass(frozen=True)
class PyTest:
    id: str
    runs: int


@dataclasses.dataclass(frozen=True)
class Timing:
    go: tuple[GoTest, ...]
    py: tuple[PyTest, ...]


def _refuse(message: str) -> LoadError:
    return LoadError(f"timing.json: {message}")


def _refuse_duplicates(pairs: list[tuple[str, object]]) -> dict[str, object]:
    out: dict[str, object] = {}
    for key, value in pairs:
        if key in out:
            raise _refuse(f"duplicate key {key!r}")
        out[key] = value
    return out


def _refuse_constant(name: str) -> None:
    raise _refuse(f"{name} is not JSON")


def _is_package_dir(value: object) -> bool:
    if type(value) is not str or not value:
        return False
    if value.startswith(("./", "/")) or value.endswith("/"):
        return False
    if "..." in value or "\\" in value:
        return False
    parts = value.split("/")
    return ".." not in parts and "" not in parts


def _is_unittest_id(value: object) -> bool:
    if type(value) is not str:
        return False
    parts = value.split(".")
    return len(parts) >= 2 and all(part.isidentifier() for part in parts)


def _positive(value: object) -> bool:
    return type(value) is int and value >= 1


def _entries(doc: dict[str, object], kind: str, keys: frozenset[str]) -> list[dict[str, object]]:
    entries = doc[kind]
    out: list[dict[str, object]] = []
    for i, entry in enumerate(entries):
        if type(entry) is not dict:
            raise _refuse(f"{kind} entry {i} is not an object")
        unknown = sorted(set(entry) - keys)
        if unknown:
            raise _refuse(f"{kind} entry {i}: unknown keys {unknown}")
        missing = sorted(keys - set(entry))
        if missing:
            raise _refuse(f"{kind} entry {i}: missing {missing}")
        out.append(entry)
    return out


def _go(entries: list[dict[str, object]]) -> tuple[GoTest, ...]:
    out: list[GoTest] = []
    seen: set[tuple[str, str]] = set()
    for i, entry in enumerate(entries):
        pkg, test, count, timeout_s = entry["pkg"], entry["test"], entry["count"], entry["timeout_s"]
        if not _is_package_dir(pkg):
            raise _refuse(f"go entry {i}: pkg {pkg!r} is not a repo-relative package directory")
        if type(test) is not str or not _GO_TEST.fullmatch(test):
            raise _refuse(f"go entry {i}: test {test!r} is not a top-level Go test name")
        if not _positive(count):
            raise _refuse(f"go entry {i}: count must be a positive integer")
        if not _positive(timeout_s):
            raise _refuse(f"go entry {i}: timeout_s must be a positive integer")
        if (pkg, test) in seen:
            raise _refuse(f"go {pkg} {test}: listed twice")
        seen.add((pkg, test))
        out.append(GoTest(pkg=pkg, test=test, count=count, timeout_s=timeout_s))
    return tuple(out)


def _py(entries: list[dict[str, object]]) -> tuple[PyTest, ...]:
    out: list[PyTest] = []
    seen: set[str] = set()
    for i, entry in enumerate(entries):
        ident, runs = entry["id"], entry["runs"]
        if not _is_unittest_id(ident):
            raise _refuse(f"py entry {i}: id {ident!r} is not a dotted unittest id")
        if not _positive(runs):
            raise _refuse(f"py entry {i}: runs must be a positive integer")
        if ident in seen:
            raise _refuse(f"py {ident}: listed twice")
        seen.add(ident)
        out.append(PyTest(id=ident, runs=runs))
    for inner in out:
        for outer in out:
            if inner.id.startswith(f"{outer.id}."):
                raise _refuse(f"py {inner.id}: inside {outer.id}, listed too")
    return tuple(out)


def parse(text: str) -> Timing:
    """Parse the timing list's text; every refusal is raised here."""
    try:
        doc = json.loads(text, object_pairs_hook=_refuse_duplicates, parse_constant=_refuse_constant)
    except ValueError as exc:
        raise _refuse(f"not UTF-8 JSON: {exc}") from None
    if type(doc) is not dict or set(doc) != _TOP:
        raise _refuse("the top level must be an object with exactly schema, go, py")
    if type(doc["schema"]) is not int or doc["schema"] != SCHEMA:
        raise _refuse("schema must be 1")
    for kind in ("go", "py"):
        if type(doc[kind]) is not list:
            raise _refuse(f"{kind} must be a list")
    go_entries = _entries(doc, "go", _GO_KEYS)
    py_entries = _entries(doc, "py", _PY_KEYS)
    return Timing(go=_go(go_entries), py=_py(py_entries))


def load(path: str = PATH) -> Timing:
    """Read the timing list at path as UTF-8 and parse it."""
    try:
        with open(path, "rb") as f:
            raw = f.read()
    except OSError as e:
        raise _refuse(f"cannot read {path}: {e.strerror}") from None
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError as exc:
        raise _refuse(f"not UTF-8 JSON: {exc}") from None
    return parse(text)
