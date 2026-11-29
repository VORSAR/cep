"""The nightly nets row and the T2 nets-anchors row: gate/nets.json, every guard test's net, each a plant its test
must catch (S1.1c-11 design note N1, N3). This part is the loader: gate/nets.json's nets and retirements, every
refusal named as `nets.json: <message>` (N1.3).

The loader is pure: no git, no build. The `from` format and the anchors themselves are checked later (N3).
"""

import dataclasses
import json
import os
import sys
import unicodedata
from collections.abc import Mapping

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))

from gate.bench import mutate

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
    """gate/nets.json's text, checked in N1.3's order, stopping at the first refusal."""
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
