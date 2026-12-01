"""The rename map's loader (S1.1c-12 design note v4 §1.3): one commit's rename map,
docs/sprints/s1-1c-12-renames/<lane>-<n>.json (§1.2), parsed and validated by rules 1 to 13 in order. It gives the
same verdict and the same message as the Go loader (tools/astequal/rmap.go, rmapcheck.go) for every input; the shared
fixtures under tools/astequal/testdata/renamemap/ hold both to it (§1.4). Every error is MapError("map <name>:
<message>"). Standard library only; it imports nothing from `gate` (a leaf, §3.1).

The loaders may differ only on non-ASCII text: identifiers (Python's str.isidentifier against Go's
token.IsIdentifier), an upper-case first letter and the quoting of a message's %q use each language's Unicode
tables."""

import ast
import builtins
import dataclasses
import io
import json.decoder
import keyword
import os
import posixpath
import re
import signal
import symtable
import sys
import tokenize
import unicodedata
from collections.abc import Callable, Sequence

NETS_FILE = "gate/nets.json"

# The map's list keys in the order of §1.2; checked and scan are lists of strings.
MAP_LISTS = ("go", "py", "files", "packages", "literals", "edits", "kept", "scan", "text", "checked")

# Go's 25 keywords (The Go Programming Language Specification, "Keywords").
GO_KEYWORDS = frozenset(
    [
        "break",
        "case",
        "chan",
        "const",
        "continue",
        "default",
        "defer",
        "else",
        "fallthrough",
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
        "return",
        "select",
        "struct",
        "switch",
        "type",
        "var",
    ]
)

# The gate/nets.json fields a kept entry may name.
KEPT_FIELDS = ("find", "replace", "patch", "guards", "test", "subtest", "py", "file", "pkg")

# The law and data files an edits entry may name.
LAW_FILES = (NETS_FILE, "gate/law.json", "gate/registry.json", "tools/importcheck/rules.json")

# The gate/nets.json fields a rename may edit.
EDITABLE_FIELDS = ("find", "replace", "patch", "file", "pkg", "guards")

INT64_MIN, INT64_MAX = -(1 << 63), (1 << 63) - 1

# encoding/json/jsontext's nesting limit.
MAX_DEPTH = 10000


class MapError(Exception):
    """A refused rename map; the message is "map <name>: <message>"."""


@dataclasses.dataclass(frozen=True)
class ObjectPath:
    """A parsed object, <scope>[#<local>[@<ordinal>][.<member>…]]: row.put#what has the scope (row, put) and the
    local what; drain#n@2 the scope (drain,), the local n and the ordinal 2; encode#field.name the scope (encode,),
    the local field and the member (name,)."""

    scope: tuple[str, ...]
    has_local: bool = False
    local: str = ""
    ordinal: int = 0  # the local's @k; 0 when absent, -1 when not a declaration ordinal
    ordinal_text: str = ""  # the text after '@', for the message
    member: tuple[str, ...] = ()

    def last(self) -> str:
        """The object's last element, the one `to` renames."""
        if self.member:
            return self.member[-1]
        if self.has_local:
            return self.local
        return self.scope[-1]


@dataclasses.dataclass(frozen=True)
class GoRename:
    pkg: str
    object: str
    path: ObjectPath
    to: str
    unexport: bool = False


@dataclasses.dataclass(frozen=True)
class PyRename:
    module: str
    object: str
    path: ObjectPath
    to: str


@dataclasses.dataclass(frozen=True)
class PathMove:
    """One files[] or packages[] entry."""

    from_: str
    to: str


@dataclasses.dataclass(frozen=True)
class LiteralEdit:
    """One literals[] entry; line is 0 when absent, -1 when not a positive integer."""

    file: str
    line: int
    from_: str
    to: str


@dataclasses.dataclass(frozen=True)
class LawEdit:
    """One edits[] entry; line is 0 when absent, -1 when not a positive integer."""

    file: str
    from_: str
    to: str
    net: str = ""
    field: str = ""
    pointer: str = ""
    has_net: bool = False
    has_field: bool = False
    has_pointer: bool = False
    line: int = 0


@dataclasses.dataclass(frozen=True)
class KeptString:
    """One kept[] entry: a source form {file, line, index, text} or a gate/nets.json form {file, net, field, index,
    context}."""

    file: str
    line: int = 0
    index: int = 0
    text: str = ""
    net: str = ""
    field: str = ""
    context: str = ""


@dataclasses.dataclass(frozen=True)
class TextFile:
    """One text[] entry; flag defaults to -update."""

    file: str
    test: str
    flag: str
    why: str


@dataclasses.dataclass(frozen=True)
class RenameMap:
    schema: int
    commit: str
    go: tuple[GoRename, ...] = ()
    py: tuple[PyRename, ...] = ()
    files: tuple[PathMove, ...] = ()
    packages: tuple[PathMove, ...] = ()
    literals: tuple[LiteralEdit, ...] = ()
    edits: tuple[LawEdit, ...] = ()
    kept: tuple[KeptString, ...] = ()
    scan: tuple[str, ...] = ()
    text: tuple[TextFile, ...] = ()
    checked: tuple[str, ...] = ()


def load_map(name: str, data: bytes) -> RenameMap:
    """Parse and validate a rename map; raises MapError("map <name>: <message>") (§1.3)."""
    m, msg = _parse_map(data)
    if msg:
        raise MapError(f"map {name}: {msg}")
    assert m is not None
    return m


def _parse_map(data: bytes) -> tuple[RenameMap | None, str]:
    """§1.3's rules in order; the first failing rule's message."""
    top, msg = _decode_map(data)
    if msg:
        return None, msg
    assert top is not None
    for top_rule in (_check_top_keys, _check_commit, _check_lists):
        if msg := top_rule(top):
            return None, msg
    m = _convert_map(top)
    for rule in (
        _check_not_empty,
        _check_language,
        _check_identifiers,
        _check_no_op,
        _check_one_to_one,
        _check_exportedness,
        _check_paths,
        _check_literals,
        _check_edits,
        _check_text,
    ):
        if msg := rule(m):
            return None, msg
    return m, ""


# Rule 1: the JSON decoder. A hand-written decoder, not json.loads, so that a duplicate key is reported where the Go
# decoder meets it (at the repeated key, before its value is read) and a number keeps its source text, as Go's
# jsontext does.


@dataclasses.dataclass(frozen=True)
class JSONNumber:
    """A JSON number's source text."""

    text: str


class NotJSON(Exception):
    pass


class DuplicateJSONKey(Exception):
    pass


@dataclasses.dataclass
class JSONObject:
    """A decoded JSON object with its keys in source order."""

    keys: list[str] = dataclasses.field(default_factory=list)
    vals: dict[str, object] = dataclasses.field(default_factory=dict)

    def has(self, k: str) -> bool:
        return k in self.vals

    def string(self, k: str) -> str:
        v = self.vals.get(k)
        return v if isinstance(v, str) else ""

    def num(self, k: str, least: int) -> int:
        """An integer value of at least least, 0 when k is absent, -1 when it is not such an integer (Go's
        strconv.Atoi on the number's text: no fraction, no exponent, within the signed 64-bit range)."""
        if k not in self.vals:
            return 0
        v = self.vals[k]
        n = _parse_int64(v.text) if isinstance(v, JSONNumber) else None
        if n is None or n < least:
            return -1
        return n

    def list(self, k: str) -> list:
        v = self.vals.get(k)
        return v if isinstance(v, list) else []


_WHITESPACE = " \t\n\r"
_NUMBER = re.compile(r"-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][-+]?[0-9]+)?")
_LITERALS = (("true", True), ("false", False), ("null", None))
_END_OF_VALUE = frozenset(_WHITESPACE + ",]}")


def _parse_int64(text: str) -> int | None:
    if not re.fullmatch(r"[-+]?[0-9]+", text, flags=re.ASCII):
        return None
    n = int(text) if len(text) <= 20 else INT64_MAX + 1
    return n if INT64_MIN <= n <= INT64_MAX else None


def skip_json_whitespace(s: str, i: int) -> int:
    while i < len(s) and s[i] in _WHITESPACE:
        i += 1
    return i


def _scalar(s: str, i: int) -> tuple[object, int]:
    """The string, number or literal at s[i]; raises NotJSON."""
    c = s[i] if i < len(s) else ""
    if c == '"':
        try:
            value, end = json.decoder.scanstring(s, i + 1, True)
        except ValueError as err:
            raise NotJSON(f"{err}") from None
        if any("\ud800" <= ch <= "\udfff" for ch in value):
            raise NotJSON(f"invalid surrogate escape in the string at offset {i}")
        return value, end
    if m := _NUMBER.match(s, i):
        end = m.end()
        if end < len(s) and s[end] not in _END_OF_VALUE:
            raise NotJSON(f"invalid character {s[end]!r} after a number at offset {end}")
        return JSONNumber(m.group()), end
    for text, value in _LITERALS:
        if s.startswith(text, i):
            end = i + len(text)
            if end < len(s) and s[end] not in _END_OF_VALUE:
                raise NotJSON(f"invalid character {s[end]!r} after a literal at offset {end}")
            return value, end
    if not c:
        raise NotJSON("unexpected end of input")
    raise NotJSON(f"invalid character {c!r} at the start of a value at offset {i}")


def decode_json_value(s: str, i: int) -> tuple[object, int]:
    """The JSON value at s[i] (after whitespace), iteratively so nesting is bounded by MAX_DEPTH, not the stack."""
    root: list[object] = []
    stack: list[tuple[object, str]] = []  # (the open container, the key its next value goes under)
    i = skip_json_whitespace(s, i)
    while True:
        c = s[i] if i < len(s) else ""
        if c in "{[":
            if len(stack) >= MAX_DEPTH:
                raise NotJSON(f"exceeded max depth at offset {i}")
            container: object = JSONObject() if c == "{" else []
            i = skip_json_whitespace(s, i + 1)
            close = "}" if c == "{" else "]"
            if i < len(s) and s[i] == close:
                value: object = container
                i += 1
            else:
                key = ""
                if isinstance(container, JSONObject):
                    key, i = _read_key(s, i, container)
                stack.append((container, key))
                continue
        else:
            value, i = _scalar(s, i)
        # Attach value to its parent and close every container that ends here.
        while True:
            if not stack:
                root.append(value)
                return root[0], i
            parent, key = stack[-1]
            if isinstance(parent, JSONObject):
                parent.keys.append(key)
                parent.vals[key] = value
            else:
                assert isinstance(parent, list)
                parent.append(value)
            i = skip_json_whitespace(s, i)
            c = s[i] if i < len(s) else ""
            close = "}" if isinstance(parent, JSONObject) else "]"
            if c == ",":
                i = skip_json_whitespace(s, i + 1)
                if isinstance(parent, JSONObject):
                    next_key, i = _read_key(s, i, parent)
                    stack[-1] = (parent, next_key)
                break
            if c == close:
                stack.pop()
                value = parent
                i += 1
                continue
            raise NotJSON(f"expected ',' or {close!r} at offset {i}")
        i = skip_json_whitespace(s, i)


def _read_key(s: str, i: int, obj: object) -> tuple[str, int]:
    """An object's next key at s[i] and the offset after its ':' and whitespace; a repeated key is refused here."""
    if i >= len(s) or s[i] != '"':
        raise NotJSON(f"expected a string for an object name at offset {i}")
    key, i = _scalar(s, i)
    assert isinstance(key, str) and isinstance(obj, JSONObject)
    if key in obj.vals:
        raise DuplicateJSONKey(key)
    i = skip_json_whitespace(s, i)
    if i >= len(s) or s[i] != ":":
        raise NotJSON(f"expected ':' after an object name at offset {i}")
    return key, skip_json_whitespace(s, i + 1)


def next_json_token_valid(s: str, i: int) -> bool:
    """Whether the text at s[i] starts a JSON token Go's ReadToken would return without error."""
    if s[i] in "{[":
        return True
    try:
        _scalar(s, i)
    except NotJSON:
        return False
    return True


def _decode_map(data: bytes) -> tuple[JSONObject | None, str]:
    """Rule 1: UTF-8 JSON, one top-level object, no duplicate key at any depth."""
    try:
        s = data.decode("utf-8")
    except UnicodeDecodeError:
        return None, "not JSON: invalid UTF-8"
    try:
        v, i = decode_json_value(s, 0)
        i = skip_json_whitespace(s, i)
        if i < len(s):
            if next_json_token_valid(s, i):
                return None, "not JSON: more than one top-level value"
            raise NotJSON(f"invalid character {s[i]!r} after the top-level value at offset {i}")
    except DuplicateJSONKey as err:
        return None, f"duplicate key {go_quote(str(err.args[0]))}"
    except NotJSON as err:
        return None, f"not JSON: {err}"
    if not isinstance(v, JSONObject):
        return None, "the top level is not an object"
    return v, ""


def go_quote(s: str) -> str:
    """Go's strconv.Quote, the messages' %q."""
    out = ['"']
    for c in s:
        o = ord(c)
        if c in '"\\':
            out.append("\\" + c)
        elif c == " " or unicodedata.category(c)[0] in "LMNPS":
            out.append(c)
        elif c in "\a\b\f\n\r\t\v":
            out.append({"\a": "\\a", "\b": "\\b", "\f": "\\f", "\n": "\\n", "\r": "\\r", "\t": "\\t", "\v": "\\v"}[c])
        elif o < 0x20 or o == 0x7F:
            out.append(f"\\x{o:02x}")
        elif o < 0x10000:
            out.append(f"\\u{o:04x}")
        else:
            out.append(f"\\U{o:08x}")
    out.append('"')
    return "".join(out)


# Rules 2 to 4, on the decoded top level.


def _check_top_keys(top: JSONObject) -> str:
    """Rule 2."""
    for k in top.keys:
        if k not in ("schema", "commit") and k not in MAP_LISTS:
            return f"unknown key {go_quote(k)}"
    schema = top.vals.get("schema")
    if not isinstance(schema, JSONNumber) or schema.text != "1":
        return "schema must be 1"
    return ""


def _check_commit(top: JSONObject) -> str:
    """Rule 3; only "\\n" breaks the line."""
    commit = top.vals.get("commit")
    if not isinstance(commit, str) or commit == "" or "\n" in commit:
        return "commit must be one non-empty line"
    return ""


def _check_lists(top: JSONObject) -> str:
    """Rule 4: each list an array of objects (of strings for scan and checked) with exactly its keys."""
    for name in MAP_LISTS:
        if name not in top.vals:
            continue
        arr = top.vals[name]
        if not isinstance(arr, list):
            return f"{name} must be an array"
        for i, e in enumerate(arr):
            if msg := _check_entry(name, e):
                return f"{name}[{i}]: {msg}"
    return ""


def _check_entry(name: str, v: object) -> str:
    if name in ("scan", "checked"):
        return "" if isinstance(v, str) else "not a string"
    if not isinstance(v, JSONObject):
        return "not an object"
    required, optional = _entry_schema(name, v)
    if name == "kept" and required[1] == "net" and v.has("line"):
        return "a nets.json kept names net, field and index, not a line"
    return _check_entry_keys(v, required, optional)


def _check_entry_keys(e: JSONObject, required: tuple[str, ...], optional: tuple[str, ...]) -> str:
    """No unknown key (in source order), every required key (in §1.2's order), then each value's type (in source
    order)."""
    for k in e.keys:
        if k not in required and k not in optional:
            return f"unknown key {go_quote(k)}"
    for k in required:
        if not e.has(k):
            return f"missing {go_quote(k)}"
    for k in e.keys:
        if msg := _check_value_type(k, e.vals[k]):
            return msg
    return ""


def _entry_schema(name: str, e: JSONObject) -> tuple[tuple[str, ...], tuple[str, ...]]:
    """A list entry's required and optional keys (§1.2); kept has a source and a nets.json form."""
    match name:
        case "go":
            return ("pkg", "object", "to"), ("unexport",)
        case "py":
            return ("module", "object", "to"), ()
        case "files" | "packages":
            return ("from", "to"), ()
        case "literals":
            return ("file", "from", "to"), ("line",)
        case "edits":
            return ("file", "from", "to"), ("net", "field", "pointer", "line")
        case "text":
            return ("file", "test", "why"), ("flag",)
    if e.string("file") == NETS_FILE:
        return ("file", "net", "field", "index", "context"), ()
    return ("file", "line", "index", "text"), ()


def _check_value_type(k: str, v: object) -> str:
    """One entry value's JSON type; line and index are checked by rules 11 and 12."""
    if k == "unexport":
        return "" if v is True else "unexport must be true when present"
    if k in ("line", "index"):
        return ""
    return "" if isinstance(v, str) else f"{k} must be a string"


# The typed map, from a top level that passed rules 1 to 4.


def _convert_map(top: JSONObject) -> RenameMap:
    go = tuple(
        GoRename(
            e.string("pkg"),
            e.string("object"),
            parse_object_path(e.string("object")),
            e.string("to"),
            e.vals.get("unexport") is True,
        )
        for e in top.list("go")
    )
    py = tuple(
        PyRename(e.string("module"), e.string("object"), parse_object_path(e.string("object")), e.string("to"))
        for e in top.list("py")
    )
    literals = tuple(
        LiteralEdit(e.string("file"), e.num("line", 1), e.string("from"), e.string("to")) for e in top.list("literals")
    )
    edits = tuple(
        LawEdit(
            e.string("file"),
            e.string("from"),
            e.string("to"),
            net=e.string("net"),
            field=e.string("field"),
            pointer=e.string("pointer"),
            has_net=e.has("net"),
            has_field=e.has("field"),
            has_pointer=e.has("pointer"),
            line=e.num("line", 1),
        )
        for e in top.list("edits")
    )
    kept = tuple(
        KeptString(
            e.string("file"),
            line=e.num("line", 1),
            index=e.num("index", 0),
            text=e.string("text"),
            net=e.string("net"),
            field=e.string("field"),
            context=e.string("context"),
        )
        for e in top.list("kept")
    )
    text = tuple(
        TextFile(e.string("file"), e.string("test"), e.string("flag") if e.has("flag") else "-update", e.string("why"))
        for e in top.list("text")
    )
    return RenameMap(
        schema=1,
        commit=top.string("commit"),
        go=go,
        py=py,
        files=tuple(PathMove(e.string("from"), e.string("to")) for e in top.list("files")),
        packages=tuple(PathMove(e.string("from"), e.string("to")) for e in top.list("packages")),
        literals=literals,
        edits=edits,
        kept=kept,
        scan=tuple(top.list("scan")),
        text=text,
        checked=tuple(top.list("checked")),
    )


def parse_object_path(obj: str) -> ObjectPath:
    """Split an object on its first '#', the scope on '.', the local part on '.' and its first element on '@'."""
    head, sep, tail = obj.partition("#")
    scope = tuple(head.split("."))
    if not sep:
        return ObjectPath(scope)
    parts = tail.split(".")
    local, at, ordinal_text = parts[0].partition("@")
    if not at:
        return ObjectPath(scope, has_local=True, local=local, member=tuple(parts[1:]))
    return ObjectPath(
        scope,
        has_local=True,
        local=local,
        ordinal=_declaration_ordinal(ordinal_text),
        ordinal_text=ordinal_text,
        member=tuple(parts[1:]),
    )


def _declaration_ordinal(s: str) -> int:
    """k ≥ 1, decimal without leading zeros; -1 when s is not one."""
    if s == "" or s[0] == "0" or any(c < "0" or c > "9" for c in s):
        return -1
    n = _parse_int64(s)
    return -1 if n is None else n


# Rules 5 to 13, on the typed map.


def _check_not_empty(m: RenameMap) -> str:
    """Rule 5."""
    if not (m.go or m.py or m.files or m.packages):
        return "nothing to rename"
    return ""


def _check_language(m: RenameMap) -> str:
    """Rule 6; a files entry's language is its from path's."""
    is_go = bool(m.go or m.packages) or any(f.from_.endswith(".go") for f in m.files)
    is_py = bool(m.py) or any(f.from_.endswith(".py") for f in m.files)
    if is_go and is_py:
        return "a map renames in one language; split the commit"
    for i, f in enumerate(m.files):
        if not f.from_.endswith(".go") and not f.from_.endswith(".py"):
            return f"files[{i}]: only .go and .py files are renamed"
    return ""


def _is_go_identifier(s: str) -> bool:
    # Go's token.IsIdentifier (letters by unicode.IsLetter) and str.isidentifier (XID_Start/XID_Continue) agree on
    # ASCII names; they may differ on non-ASCII ones.
    return s != "_" and s.isidentifier() and s not in GO_KEYWORDS


def _is_py_identifier(s: str) -> bool:
    return s != "_" and s.isidentifier() and not keyword.iskeyword(s)


def _check_identifiers(m: RenameMap) -> str:
    """Rule 7."""
    for i, g in enumerate(m.go):
        if msg := _check_names(g.path, g.to, _is_go_identifier):
            return f"go[{i}]: {msg}"
    for i, p in enumerate(m.py):
        if msg := _check_names(p.path, p.to, _is_py_identifier):
            return f"py[{i}]: {msg}"
    return ""


def _check_names(p: ObjectPath, to: str, is_ident: Callable[[str], bool]) -> str:
    for s in p.scope:
        if not is_ident(s):
            return f"{go_quote(s)} is not an identifier"
    if p.has_local:
        if not is_ident(p.local):
            return f"{go_quote(p.local)} is not an identifier"
        if p.ordinal < 0:
            return f"@{p.ordinal_text} is not a declaration ordinal"
        for s in p.member:
            if not is_ident(s):
                return f"{go_quote(s)} is not an identifier"
    if "." in to:
        return f"to renames one element; {go_quote(to)} is dotted"
    if not is_ident(to):
        return f"{go_quote(to)} is not an identifier"
    return ""


def _check_no_op(m: RenameMap) -> str:
    """Rule 8."""
    for i, g in enumerate(m.go):
        if g.to == g.path.last():
            return f"go[{i}]: {go_quote(g.to)} renames nothing"
    for i, p in enumerate(m.py):
        if p.to == p.path.last():
            return f"py[{i}]: {go_quote(p.to)} renames nothing"
    return ""


def _check_one_to_one(m: RenameMap) -> str:
    """Rule 9: per entry, "mapped twice" before "two onto one"."""
    return _one_to_one("go", [(g.pkg, g.object, g.to) for g in m.go]) or _one_to_one(
        "py", [(p.module, p.object, p.to) for p in m.py]
    )


def _one_to_one(name: str, keys: list[tuple[str, str, str]]) -> str:
    objects: set[tuple[str, str]] = set()
    targets: set[tuple[str, str, str]] = set()
    for i, (owner, obj, to) in enumerate(keys):
        if (owner, obj) in objects:
            return f"{name}[{i}]: {obj} is mapped twice"
        parent = _parent_of(obj)
        if (owner, parent, to) in targets:
            onto = f"{parent}.{to}" if parent else to
            return f"{name}[{i}]: two objects map onto {onto}"
        objects.add((owner, obj))
        targets.add((owner, parent, to))
    return ""


def _parent_of(obj: str) -> str:
    """The object cut at its last '.' or '#': row.put#what → row.put, drain#n@2 → drain, a → ""."""
    i = max(obj.rfind("."), obj.rfind("#"))
    return obj[:i] if i >= 0 else ""


def _check_exportedness(m: RenameMap) -> str:
    """Rule 10 (Go only; a #local is skipped)."""
    for i, g in enumerate(m.go):
        if msg := _exportedness(g):
            return f"go[{i}]: {msg}"
    return ""


def _exportedness(g: GoRename) -> str:
    if g.path.has_local:
        return ""
    old_exported, to_exported = _is_exported(g.path.last()), _is_exported(g.to)
    if not g.unexport and old_exported and not to_exported:
        return f'{g.object} → {g.to} unexports; flag it "unexport": true'
    if g.unexport and (not old_exported or to_exported):
        return f"unexport set, but {g.object} → {g.to} does not unexport"
    if not old_exported and to_exported:
        return f"{g.object} → {g.to} exports a name; a rename never adds to the API"
    return ""


def _is_exported(s: str) -> bool:
    """Go's unicode.IsUpper on the first letter: category Lu."""
    return bool(s) and unicodedata.category(s[0]) == "Lu"


def _clean_path(p: str) -> bool:
    """Repo-relative and /-separated with no empty, . or .. element."""
    return all(elem not in ("", ".", "..") for elem in p.split("/"))


def _not_clean(at: str, p: str) -> str:
    return f"{at}: {go_quote(p)} is not a clean repo-relative path"


def _go_path_extension(p: str) -> str:
    """Go's path.Ext: the suffix from the final '.' in the final element; "" when it has none."""
    dot, slash = p.rfind("."), p.rfind("/")
    return p[dot:] if dot > slash else ""


def _go_path_directory(p: str) -> str:
    """Go's path.Dir on a clean path."""
    slash = p.rfind("/")
    return p[:slash] if slash >= 0 else "."


def _check_paths(m: RenameMap) -> str:
    """Rule 11."""
    return (
        _check_files(m.files)
        or _check_packages(m.packages)
        or _check_file_paths(m)
        or _check_checked(m.checked)
        or _check_scan(m.scan)
        or _check_kept(m.kept)
    )


def _check_files(files: tuple[PathMove, ...]) -> str:
    for i, f in enumerate(files):
        at = f"files[{i}]"
        if not _clean_path(f.from_):
            return _not_clean(at, f.from_)
        if not _clean_path(f.to):
            return _not_clean(at, f.to)
        if f.from_ == f.to:
            return f"{at}: from and to are the same"
        if _go_path_extension(f.from_) != _go_path_extension(f.to):
            return f"{at}: from and to differ in extension"
        if _go_path_extension(f.from_) == ".go" and _go_path_directory(f.from_) != _go_path_directory(f.to):
            return f"{at}: a Go file moves only within its directory"
    return ""


def _check_packages(packages: tuple[PathMove, ...]) -> str:
    for i, p in enumerate(packages):
        at = f"packages[{i}]"
        if not _clean_path(p.from_):
            return _not_clean(at, p.from_)
        if not _clean_path(p.to):
            return _not_clean(at, p.to)
        if p.from_ == p.to:
            return f"{at}: from and to are the same"
        if p.to.startswith(p.from_ + "/") or p.from_.startswith(p.to + "/"):
            return f"{at}: from and to are nested"
    return ""


def _check_file_paths(m: RenameMap) -> str:
    """literals[].file, and text[].file before '#'."""
    for i, lit in enumerate(m.literals):
        if not _clean_path(lit.file):
            return _not_clean(f"literals[{i}]", lit.file)
    for i, t in enumerate(m.text):
        file = t.file.partition("#")[0]
        if not _clean_path(file):
            return _not_clean(f"text[{i}]", file)
    return ""


def _check_checked(checked: tuple[str, ...]) -> str:
    seen: set[str] = set()
    for i, p in enumerate(checked):
        at = f"checked[{i}]"
        if not _clean_path(p):
            return _not_clean(at, p)
        if p in seen:
            return f"checked: {go_quote(p)} listed twice"
        if not p.endswith(".md") and not p.startswith("docs/sprints/") and not p.startswith("docs/reviews/"):
            return f"{at}: {p} is live; fix the leftover or keep it"
        seen.add(p)
    return ""


def _check_scan(scan: tuple[str, ...]) -> str:
    seen: set[str] = set()
    for i, p in enumerate(scan):
        if not _clean_path(p):
            return _not_clean(f"scan[{i}]", p)
        if p in seen:
            return f"scan: {go_quote(p)} listed twice"
        seen.add(p)
    return ""


def _check_kept(kept: tuple[KeptString, ...]) -> str:
    """kept[].file is not checked as a clean path."""
    seen: set[KeptString] = set()
    for i, k in enumerate(kept):
        at = f"kept[{i}]"
        nets = k.file == NETS_FILE
        if not nets and k.line < 1:
            return f"{at}: line must be a positive integer"
        if k.index < 0:
            return f"{at}: index must be a non-negative integer"
        if not nets and k.text == "":
            return f"{at}: text must be non-empty"
        if nets and k.field not in KEPT_FIELDS:
            return f"{at}: field {k.field} is not a nets.json field"
        if k in seen:
            return f"{at}: listed twice"
        seen.add(k)
    return ""


def _check_literals(m: RenameMap) -> str:
    """Rule 12's literals part."""
    seen: set[tuple[str, int, str]] = set()
    for i, lit in enumerate(m.literals):
        at = f"literals[{i}]"
        key = (lit.file, lit.line, lit.from_)
        if lit.from_ == lit.to:
            return f"{at}: from and to are the same"
        if lit.from_ == "" or lit.to == "":
            return f"{at}: from and to must be non-empty"
        if lit.line < 0:
            return f"{at}: line must be a positive integer"
        if key in seen:
            return f"{at}: listed twice"
        seen.add(key)
    return ""


def _edit_target(e: LawEdit) -> str:
    """An edit's file and the keys that locate the edited string in it."""
    nets = e.file == NETS_FILE
    names_net_field = e.has_net and e.has_field and not e.has_pointer
    names_pointer = e.has_pointer and not e.has_net and not e.has_field
    if e.file not in LAW_FILES:
        return f"{e.file} is not a law or data file"
    if nets and not names_net_field:
        return "a nets.json edit names net and field"
    if not nets and not names_pointer:
        return f"{e.file} edits name a pointer"
    if nets and e.field not in EDITABLE_FIELDS:
        return f"field {e.field} is not editable in a rename"
    return ""


def _check_edits(m: RenameMap) -> str:
    """Rule 12's edits part."""
    for i, e in enumerate(m.edits):
        msg = _edit_target(e)
        if not msg and e.from_ == e.to:
            msg = "from and to are the same"
        if not msg and e.line < 0:
            msg = "line must be a positive integer"
        if msg:
            return f"edits[{i}]: {msg}"
    return ""


def _check_text(m: RenameMap) -> str:
    """Rule 13."""
    for i, t in enumerate(m.text):
        at = f"text[{i}]"
        if t.test == "":
            return f"{at}: test must be non-empty"
        if t.why == "":
            return f"{at}: why must be non-empty"
        if "#" in t.file:
            return f"{at}: a net is never exempt; list its edits"
        if t.file.endswith(".py") or t.file.startswith("gate/"):
            return f"{at}: {t.file} is Python-owned; no Python test regenerates a file"
    return ""


# The Python proof's index (design note §3.3): every tracked module's tree and symbol table, each py[] entry resolved
# to its binding, and each binding's symbolic key.

# The symbol-table names of a function's child scopes that hold its locals: generator expressions and lambdas (list,
# set and dict comprehensions are inlined into the function under Python 3.15, PEP 709).
CHILD_SCOPE_NAMES = ("<genexpr>", "<lambda>")

LAMBDA_SCOPE_NAME = "<lambda>"


@dataclasses.dataclass(frozen=True, order=True)
class Binding:
    """One Python binding, named by its before-side spellings: a module-level name (scope ()), a class member or a
    nested def or class (scope the path to its class or function; holder -1), or a parameter or local of the function
    at scope (holder its binding scope's index among the function's scopes: 0 the function's own, 1… its
    generator-expression and lambda child scopes in source order)."""

    module: str
    scope: tuple[str, ...]
    name: str
    holder: int = -1


@dataclasses.dataclass(frozen=True)
class PyModule:
    """One tracked module: its repo-relative path, its tree and its symbol table."""

    module: str
    path: str
    tree: ast.Module
    table: symtable.SymbolTable


def module_of_path(path: str) -> str:
    """The dotted module of a repo-relative .py path; a package's __init__.py is the package."""
    parts = path.removesuffix(".py").split("/")
    if parts[-1] == "__init__" and len(parts) > 1:
        parts.pop()
    return ".".join(parts)


def index_modules(sources: dict[str, str]) -> dict[str, PyModule]:
    """Every .py path of sources indexed by its dotted module."""
    index: dict[str, PyModule] = {}
    for path in sorted(sources):
        if not path.endswith(".py"):
            continue
        name = module_of_path(path)
        text = sources[path]
        index[name] = PyModule(name, path, ast.parse(text, path), symtable.symtable(text, path, "exec"))
    return index


DEFINITION_SCOPE_TYPES = (symtable.SymbolTableType.CLASS, symtable.SymbolTableType.FUNCTION)


def _named_children(table: symtable.SymbolTable, name: str) -> list[symtable.SymbolTable]:
    """The class and function scopes table declares as name (a def or class statement), in source order; a generic
    def's or class's scope (PEP 695) is found inside the type-parameter scope that holds it."""
    found: list[symtable.SymbolTable] = []
    for child in table.get_children():
        if child.get_name() != name:
            continue
        if child.get_type() == symtable.SymbolTableType.TYPE_PARAMETERS:
            found.extend(
                c for c in child.get_children() if c.get_name() == name and c.get_type() in DEFINITION_SCOPE_TYPES
            )
        elif child.get_type() in DEFINITION_SCOPE_TYPES:
            found.append(child)
    return found


def _type_parameter_scopes(table: symtable.SymbolTable, name: str) -> list[symtable.SymbolTable]:
    """The type-parameter scopes (PEP 695) of the generic defs and classes table declares as name, in source order."""
    return [
        c
        for c in table.get_children()
        if c.get_name() == name and c.get_type() == symtable.SymbolTableType.TYPE_PARAMETERS
    ]


def symbol_table_at(top: symtable.SymbolTable, scope: tuple[str, ...]) -> symtable.SymbolTable | None:
    """The class or function scope at a dotted scope path; the first one when a name is declared more than once."""
    table = top
    for name in scope:
        found = _named_children(table, name)
        if not found:
            return None
        table = found[0]
    return table


def _binding_scopes(function: symtable.SymbolTable) -> list[symtable.SymbolTable]:
    """The function's own scope, then its generator-expression and lambda child scopes (at any depth through such
    scopes) in source order."""
    scopes = [function]
    pending = [c for c in reversed(function.get_children()) if c.get_name() in CHILD_SCOPE_NAMES]
    while pending:
        child = pending.pop()
        scopes.append(child)
        pending.extend(c for c in reversed(child.get_children()) if c.get_name() in CHILD_SCOPE_NAMES)
    return scopes


def _binds(table: symtable.SymbolTable, holder: int, name: str) -> bool:
    """Whether the scope binds name as a parameter or local; a nested def or class in the function's own scope is a
    path element of its own, not a local."""
    try:
        symbol = table.lookup(name)
    except KeyError:
        return False
    if holder == 0 and _named_children(table, name):
        return False
    return symbol.is_parameter() or symbol.is_local()


def _is_member(table: symtable.SymbolTable, module: PyModule, scope: tuple[str, ...], name: str) -> bool:
    """Whether the class at scope defines name: a def, class-body assignment or annotation, or self.name = … in one of
    its methods."""
    try:
        symbol = table.lookup(name)
    except KeyError:
        symbol = None
    if symbol is not None and (symbol.is_assigned() or symbol.is_annotated() or symbol.is_imported()):
        return True
    return name in _instance_attributes(module.tree, scope)


def _instance_attributes(tree: ast.Module, scope: tuple[str, ...]) -> set[str]:
    """The names a method of the class at scope assigns as <first parameter>.<name>."""
    body: list[ast.stmt] = tree.body
    found: ast.ClassDef | None = None
    for name in scope:
        found = None
        for statement in body:
            if isinstance(statement, (ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)) and statement.name == name:
                found = statement if isinstance(statement, ast.ClassDef) else None
                body = statement.body
                break
    names: set[str] = set()
    if found is None:
        return names
    for method in found.body:
        if not isinstance(method, (ast.FunctionDef, ast.AsyncFunctionDef)) or not method.args.args:
            continue
        receiver = method.args.args[0].arg
        for node in ast.walk(method):
            if (
                isinstance(node, ast.Attribute)
                and isinstance(node.ctx, ast.Store)
                and isinstance(node.value, ast.Name)
                and node.value.id == receiver
            ):
                names.add(node.attr)
    return names


def resolve_scope_path(module: PyModule, scope: tuple[str, ...]) -> Binding | None:
    """name, Class.member, func.inner and Class.method.inner."""
    parent_scope, name = scope[:-1], scope[-1]
    parent = symbol_table_at(module.table, parent_scope)
    if parent is None:
        return None
    if parent.get_type() == symtable.SymbolTableType.MODULE:
        try:
            symbol = parent.lookup(name)
        except KeyError:
            return None
        bound = symbol.is_assigned() or symbol.is_imported() or bool(_named_children(parent, name))
        return Binding(module.module, (), name) if bound else None
    if parent.get_type() == symtable.SymbolTableType.CLASS:
        bound = _is_member(parent, module, parent_scope, name)
    else:
        bound = bool(_named_children(parent, name))
    return Binding(module.module, parent_scope, name) if bound else None


def _redefined_prefix(top: symtable.SymbolTable, scope: tuple[str, ...]) -> tuple[str, int]:
    """The first prefix of a scope path whose last element names more than one def or class in its scope (a property
    getter and its setter, a redefined function), with that count; ("", 0) when there is none."""
    table = top
    for i, name in enumerate(scope):
        found = _named_children(table, name)
        if len(found) > 1:
            return ".".join(scope[: i + 1]), len(found)
        if not found:
            break
        table = found[0]
    return "", 0


def _resolve_local(module: PyModule, entry: PyRename) -> tuple[Binding | None, str]:
    """<scope path>#local[@k]: the binding, or the refusal (without its py[<i>]: prefix)."""
    path = entry.path
    redefined, times = _redefined_prefix(module.table, path.scope)
    if times:
        return None, f"{redefined} is defined {times} times; a local of it cannot be named"
    function = symbol_table_at(module.table, path.scope)
    if function is None or function.get_type() != symtable.SymbolTableType.FUNCTION or path.member:
        return None, ""
    scopes = _binding_scopes(function)
    holders = [h for h, table in enumerate(scopes) if _binds(table, h, path.local)]
    if path.ordinal == 0 and len(holders) > 1:
        return None, f"{entry.object} names {len(holders)} objects; add @1 … @{len(holders)}"
    if path.ordinal > 0 and path.ordinal <= len(holders):
        holder = holders[path.ordinal - 1]
    elif path.ordinal == 0 and len(holders) == 1:
        holder = holders[0]
    else:
        return None, ""
    table = scopes[holder]
    if table.get_name() == LAMBDA_SCOPE_NAME and table.lookup(path.local).is_parameter():
        key = f"{entry.module}:{entry.object}"
        return None, f"{key} is a lambda parameter; lambda parameters are not renamed this sprint"
    return Binding(module.module, path.scope, path.local, holder), ""


def resolve_entries(index: dict[str, PyModule], rmap: RenameMap) -> tuple[list[tuple[int, Binding]], list[str]]:
    """Every py[] entry resolved to its binding, by entry index, and the refusals (design note §3.3, §3.5)."""
    resolved: list[tuple[int, Binding]] = []
    refused: list[str] = []
    for i, entry in enumerate(rmap.py):
        module = index.get(entry.module)
        binding: Binding | None = None
        message = ""
        if module is not None and entry.path.has_local:
            binding, message = _resolve_local(module, entry)
        elif module is not None and not entry.path.member:
            binding = resolve_scope_path(module, entry.path.scope)
        if message:
            refused.append(f"py[{i}]: {message}")
        elif binding is None:
            refused.append(f"py[{i}]: {entry.module} has no object {entry.object}")
        else:
            resolved.append((i, binding))
    return resolved, refused


def binding_key(index: dict[str, PyModule], binding: Binding, spellings: dict[Binding, str]) -> str:
    """The binding's symbolic key, every element spelled under spellings (binding → new spelling; empty on the after
    side) and a local's @k counted over the new spellings: <module>:<name>, <module>:<Class>.<member>,
    <module>:<scope path>#<local>@<k>."""
    path = [
        spellings.get(Binding(binding.module, binding.scope[:i], name), name) for i, name in enumerate(binding.scope)
    ]
    spelled = spellings.get(binding, binding.name)
    if binding.holder < 0:
        return f"{binding.module}:{'.'.join([*path, spelled])}"
    function = symbol_table_at(index[binding.module].table, binding.scope)
    if function is None:
        raise ValueError(f"no function scope {binding.module}:{'.'.join(binding.scope)}")
    scopes = _binding_scopes(function)
    ordinal = 1
    for holder in range(binding.holder):
        names = [s.get_name() for s in scopes[holder].get_symbols() if _binds(scopes[holder], holder, s.get_name())]
        local = Binding(binding.module, binding.scope, "", holder)
        if any(spellings.get(dataclasses.replace(local, name=n), n) == spelled for n in names):
            ordinal += 1
    return f"{binding.module}:{'.'.join(path)}#{spelled}@{ordinal}"


# Every name a module refers to, resolved to its binding (design note §3.3), and a module-qualified attribute resolved
# through its import (§3.4 step 1).


@dataclasses.dataclass(frozen=True, order=True)
class RepoModule:
    """A tracked module (or a package prefix of one) a name is bound to by an import."""

    module: str


@dataclasses.dataclass(frozen=True, order=True)
class Unresolved:
    """A name with no repo binding, kept under its spelling: kind "builtin" (a builtins name the module does not
    bind), "external" (bound by an import of a module outside the repo, or of a name a repo module does not bind),
    "type parameter" (a PEP 695 type parameter) or "unbound" (bound nowhere: __file__, a name no scope binds)."""

    spelling: str
    kind: str


type Reference = Binding | RepoModule | Unresolved

# The kinds of an Unresolved name bound outside the repo: an attribute of one is not a repo member.
OUTSIDE_KINDS = ("builtin", "external")


@dataclasses.dataclass(frozen=True)
class _Frame:
    """One scope of the walk: its table; the scope path and the table of its owner (the nearest def, class or module;
    a generator expression or lambda belongs to the function, class or module it sits in); and its holder (0 a def's
    own scope, 1… a generator-expression or lambda child scope in _binding_scopes order, -1 a class or the module)."""

    table: symtable.SymbolTable
    path: tuple[str, ...]
    owner: symtable.SymbolTable
    holder: int


def _lookup(table: symtable.SymbolTable, name: str) -> symtable.Symbol | None:
    try:
        return table.lookup(name)
    except KeyError:
        return None


# Standard-library modules whose import runs code (prints, opens a browser or IDLE, runs the regression tests): a lookup
# never imports them, nor any __main__ module (unittest.__main__ runs discovery and exits) (PR 1 review WA-1).
STDLIB_RUNNING_ON_IMPORT = frozenset({"antigravity", "this", "idlelib", "turtledemo", "test"})


def importable_stdlib(dotted: str) -> bool:
    """Whether a lookup may import what a dotted name starts with: a standard-library module, none of
    STDLIB_RUNNING_ON_IMPORT, and no __main__ part. The one list both lookups (members, base classes) read."""
    parts = dotted.split(".")
    return parts[0] in sys.stdlib_module_names and parts[0] not in STDLIB_RUNNING_ON_IMPORT and "__main__" not in parts


def is_repo_module(index: dict[str, PyModule], name: str) -> bool:
    return name in index or any(m.startswith(name + ".") for m in index)


class _ReferenceWalk:
    """One module's tree walked in step with its symbol table: each def, class, lambda and generator expression
    matched to its child table by (name, line) in source order; decorators, defaults, base classes and a generator's
    first iterable visited in the enclosing scope; annotations (evaluated lazily in annotation scopes under 3.15)
    resolved from the scope they are written in."""

    def __init__(self, index: dict[str, PyModule], module: PyModule) -> None:
        self.index = index
        self.module = module
        self.top = _Frame(module.table, (), module.table, -1)
        self.names: list[tuple[ast.Name, tuple[_Frame, ...], bool]] = []
        self.attributes: list[ast.Attribute] = []
        self.imports: dict[tuple[int, str], list[Reference]] = {}
        self.matched: set[int] = set()
        self.holders: dict[int, dict[int, int]] = {}

    def walk(self, node: ast.AST, frames: tuple[_Frame, ...]) -> None:
        match node:
            case ast.FunctionDef() | ast.AsyncFunctionDef():
                self._function(node, frames)
            case ast.ClassDef():
                self._class(node, frames)
            case ast.Lambda():
                self._signature(node.args, frames)
                frame = self._child_frame(node, "<lambda>", frames)
                self.walk(node.body, (*frames, frame))
            case ast.GeneratorExp():
                self.walk(node.generators[0].iter, frames)
                frame = self._child_frame(node, "<genexpr>", frames)
                inner = (*frames, frame)
                first = node.generators[0]
                for part in (node.elt, first.target, *first.ifs, *node.generators[1:]):
                    self.walk(part, inner)
            case ast.AnnAssign():
                self.walk(node.target, frames)
                self._annotation(node.annotation, frames)
                if node.value is not None:
                    self.walk(node.value, frames)
            case ast.TypeAlias():
                self.walk(node.name, frames)
                self._annotation(node.value, self._type_parameters(node, frames))
            case ast.Import() | ast.ImportFrom():
                self._import(node, frames[-1])
            case ast.Name():
                self.names.append((node, frames, False))
            case ast.Attribute():
                self.attributes.append(node)
                self.walk(node.value, frames)
            case _:
                for child in ast.iter_child_nodes(node):
                    self.walk(child, frames)

    def _function(self, node: ast.FunctionDef | ast.AsyncFunctionDef, frames: tuple[_Frame, ...]) -> None:
        for decorator in node.decorator_list:
            self.walk(decorator, frames)
        self._signature(node.args, frames)
        frames = self._type_parameters(node, frames)
        arguments = node.args
        for argument in (*arguments.posonlyargs, *arguments.args, arguments.vararg, *arguments.kwonlyargs):
            if argument is not None and argument.annotation is not None:
                self._annotation(argument.annotation, frames)
        if arguments.kwarg is not None and arguments.kwarg.annotation is not None:
            self._annotation(arguments.kwarg.annotation, frames)
        if node.returns is not None:
            self._annotation(node.returns, frames)
        table = self._child(frames[-1].table, node.name, node.lineno, symtable.SymbolTableType.FUNCTION)
        frame = _Frame(table, (*frames[-1].path, node.name), table, 0)
        for statement in node.body:
            self.walk(statement, (*frames, frame))

    def _class(self, node: ast.ClassDef, frames: tuple[_Frame, ...]) -> None:
        for decorator in node.decorator_list:
            self.walk(decorator, frames)
        inner = self._type_parameters(node, frames)
        for part in (*node.bases, *(argument.value for argument in node.keywords)):
            # a generic class's bases are read in its type-parameter scope, an annotation scope
            if inner is frames:
                self.walk(part, frames)
            else:
                self._annotation(part, inner)
        frames = inner
        table = self._child(frames[-1].table, node.name, node.lineno, symtable.SymbolTableType.CLASS)
        frame = _Frame(table, (*frames[-1].path, node.name), table, -1)
        for statement in node.body:
            self.walk(statement, (*frames, frame))

    def _type_parameters(
        self, node: ast.FunctionDef | ast.AsyncFunctionDef | ast.ClassDef | ast.TypeAlias, frames: tuple[_Frame, ...]
    ) -> tuple[_Frame, ...]:
        """A generic def, class or type alias (PEP 695): its type-parameter scope, which holds the def's, class's or
        alias's table and encloses its annotations, bases, value and body; each type parameter's bound, constraints
        and default are read there as annotations."""
        if not node.type_params:
            return frames
        parent = frames[-1]
        name = node.name.id if isinstance(node, ast.TypeAlias) else node.name
        table = self._child(parent.table, name, node.lineno, symtable.SymbolTableType.TYPE_PARAMETERS)
        frames = (*frames, _Frame(table, parent.path, parent.owner, -1))
        for parameter in node.type_params:
            bound = parameter.bound if isinstance(parameter, ast.TypeVar) else None
            for part in (bound, parameter.default_value):
                if part is not None:
                    self._annotation(part, frames)
        return frames

    def _signature(self, arguments: ast.arguments, frames: tuple[_Frame, ...]) -> None:
        for default in (*arguments.defaults, *arguments.kw_defaults):
            if default is not None:
                self.walk(default, frames)

    def _annotation(self, node: ast.expr, frames: tuple[_Frame, ...]) -> None:
        for part in ast.walk(node):
            if isinstance(part, ast.Name):
                self.names.append((part, frames, True))
            elif isinstance(part, ast.Attribute):
                self.attributes.append(part)

    def _child(
        self, table: symtable.SymbolTable, name: str, line: int, kind: symtable.SymbolTableType
    ) -> symtable.SymbolTable:
        """The first child table not yet matched that the node declares: its name, line and kind."""
        for child in table.get_children():
            if (
                child.get_id() not in self.matched
                and child.get_name() == name
                and child.get_lineno() == line
                and child.get_type() == kind
            ):
                self.matched.add(child.get_id())
                return child
        raise ValueError(f"{self.module.path}:{line}: no symbol table for {name}")

    def _child_frame(self, node: ast.expr, name: str, frames: tuple[_Frame, ...]) -> _Frame:
        parent = frames[-1]
        table = self._child(parent.table, name, node.lineno, symtable.SymbolTableType.FUNCTION)
        holders = self.holders.get(parent.owner.get_id())
        if holders is None:
            holders = {scope.get_id(): h for h, scope in enumerate(_binding_scopes(parent.owner))}
            self.holders[parent.owner.get_id()] = holders
        return _Frame(table, parent.path, parent.owner, holders[table.get_id()])

    def _import(self, node: ast.Import | ast.ImportFrom, frame: _Frame) -> None:
        for alias in node.names:
            if alias.name == "*":
                continue
            if isinstance(node, ast.Import):
                bound = alias.asname or alias.name.partition(".")[0]
                target = alias.name if alias.asname else bound
                reference: Reference = (
                    RepoModule(target) if is_repo_module(self.index, target) else Unresolved(bound, "external")
                )
            else:
                bound = alias.asname or alias.name
                reference = self._from_import(node, alias.name, bound)
            self.imports.setdefault((frame.table.get_id(), bound), []).append(reference)

    def _from_import(self, node: ast.ImportFrom, name: str, bound: str) -> Reference:
        base = node.module or ""
        if node.level:
            package = self.module.module.split(".")
            if not self.module.path.endswith("/__init__.py"):
                package = package[:-1]
            package = package[: len(package) - node.level + 1]
            base = ".".join([*package, base] if base else package)
        if f"{base}.{name}" in self.index:
            return RepoModule(f"{base}.{name}")
        source = self.index.get(base)
        if source is not None and resolve_scope_path(source, (name,)) is not None:
            return Binding(base, (), name)
        return Unresolved(bound, "external")

    def resolve(self, name: str, frames: tuple[_Frame, ...], annotation: bool) -> Reference:
        frame = frames[-1]
        symbol = _lookup(frame.table, name)
        kind = frame.table.get_type()
        if annotation or kind == symtable.SymbolTableType.TYPE_PARAMETERS:
            return self._annotation_scope(frames, name)
        if symbol is None or kind == symtable.SymbolTableType.MODULE:
            return self._global(name)
        if kind == symtable.SymbolTableType.CLASS:
            if symbol.is_local():
                return self._bound(frame, name)
        elif symbol.is_parameter() or symbol.is_local():
            return self._bound(frame, name)
        if symbol.is_free() or symbol.is_nonlocal():
            return self._enclosing(frames[:-1], name)
        return self._global(name)

    def _annotation_scope(self, frames: tuple[_Frame, ...], name: str) -> Reference:
        """A name an annotation scope reads (an annotation, a type alias's value, a type parameter's bound, constraints
        or default, a generic class's bases): its own type parameters, then the namespace of the class it is written
        in, then the enclosing functions, then the module (PEP 695)."""
        k = len(frames)
        while frames[k - 1].table.get_type() == symtable.SymbolTableType.TYPE_PARAMETERS:
            symbol = _lookup(frames[k - 1].table, name)
            if symbol is not None and symbol.is_local():
                return Unresolved(name, "type parameter")
            k -= 1
        frame = frames[k - 1]
        symbol = _lookup(frame.table, name)
        if frame.table.get_type() == symtable.SymbolTableType.CLASS and symbol is not None and symbol.is_local():
            return self._bound(frame, name)
        return self._enclosing(frames[:k], name)

    def _enclosing(self, frames: tuple[_Frame, ...], name: str) -> Reference:
        """The nearest enclosing function scope that binds name; class scopes do not enclose."""
        for frame in reversed(frames):
            kind = frame.table.get_type()
            if kind == symtable.SymbolTableType.MODULE:
                break
            symbol = _lookup(frame.table, name)
            if kind == symtable.SymbolTableType.TYPE_PARAMETERS and symbol is not None and symbol.is_local():
                return Unresolved(name, "type parameter")
            if kind != symtable.SymbolTableType.FUNCTION or symbol is None:
                continue
            if symbol.is_parameter() or symbol.is_local():
                return self._bound(frame, name)
        return self._global(name)

    def _global(self, name: str) -> Reference:
        symbol = _lookup(self.module.table, name)
        if symbol is not None and (
            symbol.is_local() or symbol.is_assigned() or symbol.is_imported() or symbol.is_declared_global()
        ):
            return self._bound(self.top, name)
        if hasattr(builtins, name):
            return Unresolved(name, "builtin")
        return Unresolved(name, "unbound")

    def _bound(self, frame: _Frame, name: str) -> Reference:
        """The binding name has in frame's scope: the import's target when one import binds it there."""
        targets = self.imports.get((frame.table.get_id(), name), [])
        if targets and all(t == targets[0] for t in targets):
            return targets[0]
        if frame.holder < 0 or (frame.holder == 0 and _named_children(frame.table, name)):
            return Binding(self.module.module, frame.path, name)
        return Binding(self.module.module, frame.path, name, frame.holder)


def _name_references(index: dict[str, PyModule], module: str) -> tuple[dict[ast.expr, Reference], list[ast.Attribute]]:
    """Every ast.Name of the module resolved (§3.3), and every ast.Attribute the walk saw, in walk order."""
    walker = _ReferenceWalk(index, index[module])
    for statement in walker.module.tree.body:
        walker.walk(statement, (walker.top,))
    found: dict[ast.expr, Reference] = {}
    for node, frames, annotation in walker.names:
        found[node] = walker.resolve(node.id, frames, annotation)
    return found, walker.attributes


# The expressions that open a scope of their own, or (a comprehension, inlined) bind names, where the walk would read
# their names under the wrong rules: inside an annotation scope a body does not see the class namespace the scope sees,
# and a lambda's parameters are no ast.Name (P-ANNOTATION).
SCOPE_FORMS: dict[type[ast.expr], str] = {
    ast.Lambda: "a lambda",
    ast.GeneratorExp: "a generator expression",
    ast.ListComp: "a list comprehension",
    ast.SetComp: "a set comprehension",
    ast.DictComp: "a dict comprehension",
}
type Comprehension = ast.ListComp | ast.SetComp | ast.DictComp


def scope_form_refusals(index: dict[str, PyModule]) -> list[str]:
    """P-ANNOTATION and P-CLASSCOMP: every place where a name is read under scope rules the walk does not follow -
    a lambda, generator expression or comprehension in an annotation scope; in a class body's comprehension, a name
    its class binds or a lambda or generator expression reading a name the comprehension binds. A py map over a tree
    holding one is refused, naming the place."""
    refused: list[str] = []
    for name in sorted(index):
        module = index[name]
        for part in _annotation_scope_parts(module.tree):
            refused += [
                f"py: {SCOPE_FORMS[type(node)]} in an annotation scope at {module.path}:{node.lineno}; the proof does "
                "not resolve its names"
                for node in ast.walk(part)
                if type(node) in SCOPE_FORMS
            ]
        refused += _class_comprehension_refusals(module)
    return refused


def _annotation_scope_parts(tree: ast.Module) -> list[ast.expr]:
    """Every expression the module evaluates in an annotation scope (PEP 649, PEP 695): annotations, type aliases'
    values, type parameters' bounds, constraints and defaults, and a generic class's bases and keywords."""
    parts: list[ast.expr | None] = []
    for node in ast.walk(tree):
        match node:
            case ast.arg() | ast.AnnAssign():
                parts.append(node.annotation)
            case ast.FunctionDef() | ast.AsyncFunctionDef():
                parts.append(node.returns)
            case ast.TypeAlias():
                parts.append(node.value)
            case ast.TypeVar():
                parts += [node.bound, node.default_value]
            case ast.ParamSpec() | ast.TypeVarTuple():
                parts.append(node.default_value)
            case ast.ClassDef(type_params=[_, *_]):
                parts += [*node.bases, *(argument.value for argument in node.keywords)]
    return [part for part in parts if part is not None]


def _class_comprehension_refusals(module: PyModule) -> list[str]:
    """P-CLASSCOMP: a list, set or dict comprehension in a class body is inlined (PEP 709), so the symbol table merges
    its names into the class's; yet outside its first iterable it does not see the class's names, and the walk reads
    them from the class. Refused where that reading differs from Python's."""
    tables: dict[tuple[str, int], symtable.SymbolTable] = {}
    pending = [module.table]
    while pending:
        table = pending.pop()
        if table.get_type() == symtable.SymbolTableType.CLASS:
            tables[(table.get_name(), table.get_lineno())] = table
        pending += table.get_children()
    refused: list[str] = []
    for node in ast.walk(module.tree):
        if not isinstance(node, ast.ClassDef):
            continue
        table = tables[(node.name, node.lineno)]
        for comprehension in _class_scope_comprehensions(node):
            for read in _inner_reads(comprehension, frozenset()):
                if not isinstance(read, ast.Name):
                    refused.append(
                        f"py: {SCOPE_FORMS[type(read)]} in a comprehension in a class body at {module.path}:"
                        f"{read.lineno} reads a name the comprehension binds; the proof does not resolve it"
                    )
                elif (symbol := _lookup(table, read.id)) is not None and symbol.is_local():
                    refused.append(
                        f'py: a comprehension in a class body at {module.path}:{read.lineno} reads "{read.id}", a name '
                        "its class binds, which it does not see; the proof does not resolve it"
                    )
    return refused


def _class_scope_comprehensions(node: ast.ClassDef) -> list[Comprehension]:
    """The comprehensions the class body evaluates in its own scope: not inside a def, lambda or generator expression
    (each a scope of its own; their defaults and a generator's first iterable are the class's), a nested class's body,
    or an annotation scope (P-ANNOTATION's)."""
    found: list[Comprehension] = []
    pending: list[ast.AST] = list(node.body)
    while pending:
        part = pending.pop()
        match part:
            case ast.FunctionDef() | ast.AsyncFunctionDef() | ast.Lambda():
                decorators = [] if isinstance(part, ast.Lambda) else part.decorator_list
                pending += [*decorators, *part.args.defaults, *(d for d in part.args.kw_defaults if d is not None)]
            case ast.ClassDef():
                pending += part.decorator_list
                if not part.type_params:
                    pending += [*part.bases, *part.keywords]
            case ast.GeneratorExp():
                pending.append(part.generators[0].iter)
            case ast.ListComp() | ast.SetComp() | ast.DictComp():
                found.append(part)
                pending.append(part.generators[0].iter)
            case ast.AnnAssign():
                pending += [part.target, *([part.value] if part.value is not None else [])]
            case ast.TypeAlias():
                pending.append(part.name)
            case _:
                pending += ast.iter_child_nodes(part)
    return found


def _inner_reads(node: Comprehension, outer: frozenset[str]) -> list[ast.Name | ast.Lambda | ast.GeneratorExp]:
    """What a class-body comprehension reads outside its first iterable: each name its targets (and outer's) do not
    bind, and each lambda or generator expression whose own scope spells a name they bind. What such a scope's
    parent evaluates - a lambda's defaults, a generator expression's first iterable - and a nested comprehension
    (inlined) are read in the comprehension's scope: here, a nested comprehension's own parts with its targets
    added."""
    bound = outer | {n.id for g in node.generators for n in ast.walk(g.target) if isinstance(n, ast.Name)}
    own: list[ast.AST] = [node.key, node.value] if isinstance(node, ast.DictComp) else [node.elt]
    own += [part for g in node.generators for part in (g.target, *g.ifs)]
    own += [g.iter for g in node.generators[1:]]
    found: list[ast.Name | ast.Lambda | ast.GeneratorExp] = []
    while own:
        part = own.pop()
        match part:
            case ast.Name(ctx=ast.Load()) if part.id not in bound:
                found.append(part)
            case ast.Lambda():
                own += [*part.args.defaults, *(d for d in part.args.kw_defaults if d is not None)]
                if _spells(part.body, bound):
                    found.append(part)
            case ast.GeneratorExp():
                first = part.generators[0]
                own.append(first.iter)
                inner = [part.elt, first.target, *first.ifs, *part.generators[1:]]
                if any(_spells(p, bound) for p in inner):
                    found.append(part)
            case ast.ListComp() | ast.SetComp() | ast.DictComp():
                own.append(part.generators[0].iter)
                found += _inner_reads(part, bound)
            case _:
                own += ast.iter_child_nodes(part)
    return found


def _spells(node: ast.AST, names: frozenset[str]) -> bool:
    return any(isinstance(n, ast.Name) and n.id in names for n in ast.walk(node))


def class_node(tree: ast.Module, path: tuple[str, ...]) -> ast.ClassDef | None:
    """The class statement at a scope path (through defs and classes); the first one when a name is declared more
    than once in a body."""
    body: list[ast.stmt] = tree.body
    found: ast.stmt | None = None
    for name in path:
        found = next(
            (
                s
                for s in body
                if isinstance(s, (ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)) and s.name == name
            ),
            None,
        )
        if found is None:
            return None
        body = found.body
    return found if isinstance(found, ast.ClassDef) else None


class Hierarchy:
    """Every repo class's repo bases and method resolution order, each module's names resolved once (§3.4 step 2). A
    class is named by its Binding (the scope that binds it and its name)."""

    def __init__(self, index: dict[str, PyModule]) -> None:
        self.index = index
        self._names: dict[str, dict[ast.expr, Reference]] = {}
        self._mro: dict[Binding, tuple[Binding, ...]] = {}

    def names(self, module: str) -> dict[ast.expr, Reference]:
        found = self._names.get(module)
        if found is None:
            found, _ = _name_references(self.index, module)
            self._names[module] = found
        return found

    def is_class(self, reference: Reference | None) -> bool:
        if not isinstance(reference, Binding) or reference.holder >= 0 or reference.module not in self.index:
            return False
        table = symbol_table_at(self.index[reference.module].table, (*reference.scope, reference.name))
        return table is not None and table.get_type() == symtable.SymbolTableType.CLASS

    def node(self, cls: Binding) -> ast.ClassDef | None:
        return class_node(self.index[cls.module].tree, (*cls.scope, cls.name))

    def bases(self, cls: Binding) -> tuple[Binding, ...]:
        """The class's bases that are repo classes, in order; a base outside the repo is skipped."""
        node = self.node(cls)
        if node is None:
            return ()
        found = (self.base_class(cls.module, base) for base in node.bases)
        return tuple(b for b in found if b is not None)

    def base_class(self, module: str, base: ast.expr) -> Binding | None:
        """The repo class a base expression of a class in module names, through the re-exports of a name a module
        binds by its own from-import (to a fixed point); None for anything else."""
        names = self.names(module)
        reference = names.get(base)
        if reference is None and isinstance(base, ast.Attribute):
            reference = self._module_attribute(base, names)
        seen: set[Binding] = set()
        while isinstance(reference, Binding) and not self.is_class(reference) and reference not in seen:
            seen.add(reference)
            reference = self._reexported(reference)
        return reference if isinstance(reference, Binding) and self.is_class(reference) else None

    def _reexported(self, name: Binding) -> Reference | None:
        """What a module-level name refers to when its module binds it only by top-level from-imports of one target
        (no assignment, def, class or plain import binds it)."""
        if name.scope or name.holder >= 0 or name.module not in self.index:
            return None
        module = self.index[name.module]
        symbol = _lookup(module.table, name.name)
        if symbol is None or symbol.is_assigned() or _named_children(module.table, name.name):
            return None
        walker = _ReferenceWalk(self.index, module)
        targets: list[Reference] = []
        for statement in module.tree.body:
            if not isinstance(statement, (ast.Import, ast.ImportFrom)):
                continue
            for alias in statement.names:
                bound = alias.asname or alias.name.partition(".")[0]
                if bound != name.name:
                    continue
                if isinstance(statement, ast.Import):
                    return None
                targets.append(walker._from_import(statement, alias.name, bound))
        return targets[0] if targets and all(t == targets[0] for t in targets) else None

    def _module_attribute(self, node: ast.Attribute, names: dict[ast.expr, Reference]) -> Reference | None:
        value = names.get(node.value)
        if (
            isinstance(value, RepoModule)
            and value.module in self.index
            and resolve_scope_path(self.index[value.module], (node.attr,)) is not None
        ):
            return Binding(value.module, (), node.attr)
        return None

    def mro(self, cls: Binding) -> tuple[Binding, ...]:
        """The class, then its repo bases in C3 order (depth first, left to right, when C3 has no answer)."""
        cached = self._mro.get(cls)
        if cached is not None:
            return cached
        self._mro[cls] = (cls,)  # a cycle stops here
        chains = [list(self.mro(b)) for b in self.bases(cls)]
        chains.append(list(self.bases(cls)))
        order = [cls]
        while any(chains):
            head = next((c[0] for c in chains if c and not any(c[0] in d[1:] for d in chains)), None)
            if head is None:
                order.extend(b for c in chains for b in c if b not in order)
                break
            order.append(head)
            chains = [[b for b in c if b != head] for c in chains]
        result = tuple(dict.fromkeys(order))
        self._mro[cls] = result
        return result

    def defines(self, cls: Binding, name: str) -> bool:
        """Whether the class defines name: a def, a class-body assignment or annotation, or self.name = … in one of its
        methods."""
        path = (*cls.scope, cls.name)
        table = symbol_table_at(self.index[cls.module].table, path)
        return table is not None and _is_member(table, self.index[cls.module], path, name)

    def lookup(self, cls: Binding, name: str) -> Binding | None:
        """C.name through C's MRO: the member of the first class that defines it."""
        for owner in self.mro(cls):
            if self.defines(owner, name):
                return Binding(owner.module, (*owner.scope, owner.name), name)
        return None

    def receiver_class(self, reference: Reference | None) -> Binding | None:
        """The class whose method's first parameter (self or cls, not of a staticmethod) the reference is."""
        if not isinstance(reference, Binding) or reference.holder != 0 or len(reference.scope) < 1:
            return None
        cls = Binding(reference.module, reference.scope[:-2], reference.scope[-2]) if len(reference.scope) > 1 else None
        if cls is None or not self.is_class(cls):
            return None
        node = self.node(cls)
        method = reference.scope[-1]
        for statement in node.body if node is not None else []:
            if not isinstance(statement, (ast.FunctionDef, ast.AsyncFunctionDef)) or statement.name != method:
                continue
            static = any(isinstance(d, ast.Name) and d.id == "staticmethod" for d in statement.decorator_list)
            parameters = [*statement.args.posonlyargs, *statement.args.args]
            if not static and parameters and parameters[0].arg == reference.name:
                return cls
        return None


def references(
    index: dict[str, PyModule], module: str, hierarchy: Hierarchy | None = None
) -> dict[ast.expr, Reference]:
    """Every ast.Name of the module (load, store and delete) mapped to what it denotes: a Binding (a module-level name,
    a class member, a nested def or class, or a parameter or local of a function with its holder), a RepoModule (a
    name an import binds to a tracked module) or an Unresolved name. Every ast.Attribute X.attr (§3.4): X a repo
    module M → M:attr when M binds attr at module level, RepoModule(M.attr) when that is a repo module (or a package
    prefix of one), absent otherwise; X a repo class C, or self/cls (the first parameter of a method of C) → the
    member of the first class in C's MRO that defines attr; X a name bound outside the repo (a builtin, an external
    import) or an absent attribute → absent (an object outside the repo, not a repo member); anything else
    Unresolved(attr, "attribute")."""
    hierarchy = hierarchy or Hierarchy(index)
    found, attributes = _name_references(index, module)
    hierarchy._names.setdefault(module, dict(found))
    done: set[int] = set()

    def attribute(node: ast.Attribute) -> Reference | None:
        if id(node) in done:
            return found.get(node)
        done.add(id(node))
        value = attribute(node.value) if isinstance(node.value, ast.Attribute) else found.get(node.value)
        reference: Reference | None
        if isinstance(value, RepoModule):
            dotted = f"{value.module}.{node.attr}"
            if value.module in index and resolve_scope_path(index[value.module], (node.attr,)) is not None:
                reference = Binding(value.module, (), node.attr)
            elif is_repo_module(index, dotted):
                reference = RepoModule(dotted)
            else:
                reference = None
        elif (isinstance(node.value, ast.Attribute) and value is None) or (
            isinstance(node.value, ast.Name) and isinstance(value, Unresolved) and value.kind in OUTSIDE_KINDS
        ):
            reference = None
        else:
            cls = value if hierarchy.is_class(value) else hierarchy.receiver_class(value)
            member = hierarchy.lookup(cls, node.attr) if isinstance(cls, Binding) else None
            reference = member or Unresolved(node.attr, "attribute")
        if reference is not None:
            found[node] = reference
        return reference

    for node in attributes:
        attribute(node)
    return found


# A rename reached through a module that imports the object again (D-REIMPORT): `from a import old` in b makes b.old a
# name of b's own, which a correct rename spells b.new. Its spelling follows the object's only where b's module scope
# binds the name by that import alone and the new spelling is free there; anything else keeps its own name.


def _module_scope(tree: ast.Module) -> list[ast.AST]:
    """Every node of the module's own scope: what no def, class or lambda body holds (a def or class itself is in)."""
    found: list[ast.AST] = []
    pending: list[ast.AST] = list(tree.body)
    while pending:
        node = pending.pop()
        found.append(node)
        if not isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef, ast.Lambda)):
            pending.extend(ast.iter_child_nodes(node))
    return found


def _names_bound(module: PyModule) -> set[str]:
    """Every name the module's scope may bind: its own statements' and the names a function declares global."""
    names = {name for node in ast.walk(module.tree) if isinstance(node, ast.Global) for name in node.names}
    for symbol in module.table.get_symbols():
        if symbol.is_assigned() or symbol.is_imported() or _named_children(module.table, symbol.get_name()):
            names.add(symbol.get_name())
    return names


def _reimports(index: dict[str, PyModule], module: PyModule) -> dict[str, Binding]:
    """The names the module's scope binds only by importing one repo object (under any name): no star import,
    assignment, def, class, global declaration or submodule of the name."""
    targets: dict[str, set[Binding | None]] = {}
    for node in _module_scope(module.tree):
        if not isinstance(node, (ast.Import, ast.ImportFrom)):
            continue
        for alias in node.names:
            if alias.name == "*":
                return {}
            bound = alias.asname or (alias.name.partition(".")[0] if isinstance(node, ast.Import) else alias.name)
            target: Binding | None = None
            if isinstance(node, ast.ImportFrom) and not node.level and node.module in index:
                target = Binding(node.module, (), alias.name)
            targets.setdefault(bound, set()).add(target)
    declared = {name for node in ast.walk(module.tree) if isinstance(node, ast.Global) for name in node.names}
    found: dict[str, Binding] = {}
    for name, bound_to in targets.items():
        (target, *others) = bound_to
        symbol = _lookup(module.table, name)
        own = symbol is None or symbol.is_assigned() or bool(_named_children(module.table, name)) or name in declared
        if target is not None and not others and not own and not is_repo_module(index, f"{module.module}.{name}"):
            found[name] = target
    return found


def _reimported_spellings(index: dict[str, PyModule], spellings: dict[Binding, str]) -> dict[Binding, str]:
    """Every module's re-imported name whose object the map renames, through any number of modules, with its new
    spelling; a name is left out where its module would then bind two names of one spelling."""
    reimports = {name: _reimports(index, module) for name, module in sorted(index.items())}
    blocked: set[Binding] = set()
    while True:
        found: dict[Binding, str] = {}
        grown = True
        while grown:
            grown = False
            for module, names in reimports.items():
                for name, target in names.items():
                    own = Binding(module, (), name)
                    to = spellings.get(target) or found.get(target)
                    if to and name == target.name and own not in found and own not in blocked:
                        found[own] = to
                        grown = True
        taken = {
            own
            for own, to in found.items()
            if is_repo_module(index, f"{own.module}.{to}")
            or _spelled_again(index[own.module], own, to, {**spellings, **found})
        }
        if not taken:
            return found
        blocked |= taken


def _spelled_again(module: PyModule, own: Binding, to: str, spellings: dict[Binding, str]) -> bool:
    """Whether another name of the module's scope is spelled to, under the map."""
    others = _names_bound(module) - {own.name}
    return any(spellings.get(Binding(module.module, (), name), name) == to for name in others)


# The pure core (design note §3.1): the refusals in order, then every compared module's canonical form (§3.2, §3.7).

GO_MAP_REFUSAL = "the map renames Go objects; run astequal -renames"
NOTHING_COMPARED_REFUSAL = "the map renames Python objects but no .py file differs; nothing was compared"
STRING_RULE_MISSING_REFUSAL = "py: the string rule is not built yet; the proof cannot judge strings"

# §2.4a's scope relations, as a refusal prints them (the Go proof's texts).
SAME_SCOPE = "in the same scope as"
INSIDE_SCOPE = "in a scope inside"
ENCLOSING_SCOPE = "in a scope enclosing"


@dataclasses.dataclass(frozen=True)
class Verdict:
    refused: tuple[str, ...]
    differ: tuple[str, ...]
    linked: tuple[str, ...]
    checked: tuple[str, ...]
    modules: int
    statements: int
    renamed: int
    read: tuple[str, ...] = ()  # "read by the reviewers: <path>": each changed .md file (§2.9)


def compare(
    before: dict[str, str],
    after: dict[str, str],
    rmap: RenameMap,
    changed: frozenset[str],
    *,
    leftover_scan: bool = True,
) -> Verdict:
    """The Python proof's verdict on one rename commit (§3.1): before/after map a repo-relative path to its text,
    changed is every path that differs. Refused (every refusal, nothing compared) or the differences, module by module
    in canonical form; else, when nothing differs, the leftover scan (§2.10) over the after side's non-.py texts: its
    refusals, or its printed lines (checked) and the counts. Rule N's mutant compare (tie 2) passes leftover_scan
    False: its sides are Python files only, so the scan would find no file and refuse every kept entry."""
    if rmap.go:
        return Verdict((GO_MAP_REFUSAL,), (), (), (), 0, 0, 0)
    refused: list[str] = []
    if rmap.py and not any(p.endswith(".py") for p in changed):
        refused.append(NOTHING_COMPARED_REFUSAL)
    before_index, after_index = index_modules(before), index_modules(after)
    resolved, unresolved = resolve_entries(before_index, rmap)
    refused += unresolved
    refused += scope_refusals(before_index, rmap, resolved)
    refused += scope_form_refusals(before_index)
    # The rule families are sibling modules that import this one, so they load here, from this module's own tree.
    from gate.bench import rename_lookups, rename_members, rename_others, rename_strings

    member_refused, linked = rename_members.member_refusals(before_index, rmap, resolved)
    refused += member_refused
    refused += rename_lookups.lookup_refusals(before_index, rmap, resolved)
    string_rule = getattr(rename_strings, "string_refusals", None)
    if string_rule is None:
        refused.append(STRING_RULE_MISSING_REFUSAL)
    else:
        refused += string_rule(before_index, after_index, rmap, resolved, before, after)
    others = rename_others.judge_other_files(before, after, rmap, changed)
    refused += others.refused
    edited, edited_by = _literals_applied(before, rmap)
    refused += _unparsable_literal_refusals(rmap, edited, edited_by)
    if refused:
        return Verdict(tuple(refused), (), tuple(linked), (), 0, 0, 0)
    # the scan reads the before modules' trees, which the canonical forms below rewrite in place: it runs first, and
    # its verdict counts only when nothing differs
    scan_refused, printed = (
        _leftover_scan(before_index, before, after, rmap, changed, resolved) if leftover_scan else ([], [])
    )
    pairs = _compared_modules(before_index, after_index, rmap, changed, resolved)
    spellings = {binding: rmap.py[i].to for i, binding in resolved}
    moves = _module_moves(rmap)
    compared_index = {**before_index, **index_modules(edited)}
    compared_before = {**before, **edited}
    spellings |= _reimported_spellings(compared_index, spellings)
    before_forms = _canonical_forms(compared_index, [b for b, _ in pairs if b], spellings, moves)
    after_forms = _canonical_forms(after_index, [a for _, a in pairs if a], {}, {})
    differ: list[str] = []
    statements = 0
    for before_name, after_name in pairs:
        old = before_forms.get(before_name, [])
        new = after_forms.get(after_name, [])
        statements += len(new)
        difference = _first_difference(old, new)
        if not difference and before_name and after_name:
            difference = _directive_comment_difference(
                compared_before[compared_index[before_name].path], after[after_index[after_name].path], rmap
            )
        if difference:
            differ.append(f"{after_name or before_name}: {difference} differs")
    differ += others.differ
    if differ:
        return Verdict((), tuple(differ), tuple(linked), (), len(pairs), statements, len(resolved), others.read)
    if scan_refused:
        return Verdict(tuple(scan_refused), (), tuple(linked), (), 0, 0, 0)
    return Verdict((), (), tuple(linked), tuple(printed), len(pairs), statements, len(resolved), others.read)


def _leftover_scan(
    before_index: dict[str, PyModule],
    before: dict[str, str],
    after: dict[str, str],
    rmap: RenameMap,
    changed: frozenset[str],
    resolved: list[tuple[int, Binding]],
) -> tuple[list[str], list[str]]:
    """The leftover scan (§2.10) over every after-side text but the commit's own map, which spells every old name by
    construction (§2.9's table: "the map itself"); an unchanged path's before text is its after text."""
    from gate.bench import rename_others, rename_scan

    prefix, map_name = rename_others.MAP_DIR, rename_others.MAP_NAME
    scanned = {
        path: text
        for path, text in after.items()
        if not (path in changed and path.startswith(prefix) and map_name.fullmatch(path.removeprefix(prefix)))
    }
    unchanged = {path: text for path, text in after.items() if path not in changed}
    return rename_scan.scan_refusals(before_index, {**unchanged, **before}, scanned, rmap, resolved)


def _literals_applied(before: dict[str, str], rmap: RenameMap) -> tuple[dict[str, str], dict[str, int]]:
    """Each before-side .py file a literals entry edits, with every such entry applied at the span rename_strings
    locates (fix round P-F1): a copy for the canonical compare only; the scan and kept mapping read the real before
    text. An entry not located (rename_strings refuses it) is left out; of two overlapping entries, the later one in
    the file is applied and the other left out. Also each edited path's first applied entry's index."""
    from gate.bench import rename_strings

    spans: dict[str, list[tuple[int, int, str]]] = {}
    first_entry: dict[str, int] = {}
    for i, literal in enumerate(rmap.literals):
        path = rename_strings._before_path(rmap, literal.file)
        if not literal.file.endswith(".py") or path not in before:
            continue
        start, message = rename_strings.locate_literal(i, literal, before[path])
        if not message:
            spans.setdefault(path, []).append((start, start + len(literal.from_), literal.to))
            first_entry.setdefault(path, i)
    edited: dict[str, str] = {}
    for path in sorted(spans):
        text, end_bound = before[path], len(before[path])
        for start, end, to in sorted(spans[path], reverse=True):
            if end <= end_bound:
                text, end_bound = text[:start] + to + text[end:], start
        edited[path] = text
    return edited, first_entry


def _unparsable_literal_refusals(rmap: RenameMap, edited: dict[str, str], first_entry: dict[str, int]) -> list[str]:
    """A refusal for each before-side module a literals entry leaves unparsable (FP-CORE1 open item 1), naming the
    file's first applied entry."""
    refusals: list[str] = []
    for path in sorted(edited):
        try:
            ast.parse(edited[path], path)
            symtable.symtable(edited[path], path, "exec")
        except SyntaxError as e:
            literal = rmap.literals[first_entry[path]]
            refusals.append(
                f"literals[{first_entry[path]}]: {literal.file}:{literal.line}: "
                f"the module does not parse after the literal: {e.msg}"
            )
    return refusals


def _module_moves(rmap: RenameMap) -> dict[str, str]:
    """Every files[] entry of a .py module: its before module → its after module (K4p, §3.7)."""
    return {
        module_of_path(f.from_): module_of_path(f.to)
        for f in rmap.files
        if f.from_.endswith(".py") and f.to.endswith(".py")
    }


def _imported_modules(index: dict[str, PyModule], module: PyModule) -> set[str]:
    """The repo modules a module's import statements name (anywhere in it; a relative import is left out)."""
    found: set[str] = set()
    for node in ast.walk(module.tree):
        if isinstance(node, ast.Import):
            found |= {alias.name for alias in node.names if alias.name in index}
        elif isinstance(node, ast.ImportFrom) and not node.level and node.module:
            if node.module in index:
                found.add(node.module)
            found |= {f"{node.module}.{alias.name}" for alias in node.names} & index.keys()
    return found


def _is_class_member(hierarchy: Hierarchy, binding: Binding) -> bool:
    """Whether the binding is a member of a repo class: a method, a class attribute or a field."""
    owner = Binding(binding.module, binding.scope[:-1], binding.scope[-1]) if binding.scope else None
    return binding.holder < 0 and hierarchy.is_class(owner)


def _modules_spelling_members(index: dict[str, PyModule], resolved: list[tuple[int, Binding]]) -> set[str]:
    """The modules that spell a renamed class member's old name as an attribute, a call keyword or a class pattern's
    keyword (fix round P-E9): an instance reaches a module that imports nothing from the member's module."""
    hierarchy = Hierarchy(index)
    spellings = {binding.name for _, binding in resolved if _is_class_member(hierarchy, binding)}
    if not spellings:
        return set()
    return {
        name
        for name, module in index.items()
        if any(
            (isinstance(node, ast.Attribute) and node.attr in spellings)
            or (isinstance(node, ast.keyword) and node.arg in spellings)
            or (isinstance(node, ast.MatchClass) and not spellings.isdisjoint(node.kwd_attrs))
            for node in ast.walk(module.tree)
        )
    }


def _compared_modules(
    before_index: dict[str, PyModule],
    after_index: dict[str, PyModule],
    rmap: RenameMap,
    changed: frozenset[str],
    resolved: list[tuple[int, Binding]],
) -> list[tuple[str, str]]:
    """(before module, after module) of every changed .py module, every module that imports, directly or not, a module
    declaring a renamed object (§3.2), and every module that spells a renamed member's old name (P-E9); a files[] entry
    pairs its before module with its after module (§3.7); a module on one side only is paired with "". Sorted."""
    moves = _module_moves(rmap)
    declaring = {binding.module for _, binding in resolved} | (moves.keys() & before_index.keys())
    importers: dict[str, set[str]] = {}
    for name, module in before_index.items():
        for imported in _imported_modules(before_index, module):
            importers.setdefault(imported, set()).add(name)
    reached = set(declaring)
    pending = sorted(declaring)
    while pending:
        for importer in sorted(importers.get(pending.pop(), set())):
            if importer not in reached:
                reached.add(importer)
                pending.append(importer)
    after_of = {**{m: m for m in before_index}, **moves}
    before_of = {to: m for m, to in moves.items()}
    pairs: set[tuple[str, str]] = set()
    for path in changed:
        if not path.endswith(".py"):
            continue
        module = module_of_path(path)
        if module in moves:
            pairs.add((module, moves[module]))
        elif module in before_of:
            pairs.add((before_of[module], module))
        else:
            pairs.add((module if module in before_index else "", module if module in after_index else ""))
    for module in reached | _modules_spelling_members(before_index, resolved):
        target = after_of[module]
        pairs.add((module, target if target in after_index else ""))
    return sorted(pairs)


def _first_difference(old: list[tuple[str, str]], new: list[tuple[str, str]]) -> str:
    """The first differing top-level statement's label (the after side's when it has one): "" when equal."""
    for k in range(max(len(old), len(new))):
        if k >= len(old) or k >= len(new) or old[k][1] != new[k][1]:
            return new[k][0] if k < len(new) else old[k][0]
    return ""


def _canonical_forms(
    index: dict[str, PyModule], modules: list[str], spellings: dict[Binding, str], moves: dict[str, str]
) -> dict[str, list[tuple[str, str]]]:
    """Each module's top-level statements as (label, ast.dump) with docstrings removed (kept in a module whose code
    reads them, fix round P-E2) and every binding and reference rewritten to its symbolic key under spellings (§3.2).
    Every module's rewrites are computed before any tree is changed, since resolving one module's references reads
    other modules' trees."""
    hierarchy = Hierarchy(index)
    rewrites = {module: _Rewrites(index, module, spellings, moves, hierarchy).collect() for module in modules}
    forms: dict[str, list[tuple[str, str]]] = {}
    for module in modules:
        tree = index[module].tree
        reads_docstrings = _reads_docstrings(tree)
        labels = _statement_labels(tree.body if reads_docstrings else _without_docstring(tree.body))
        for node, field, text in rewrites[module]:
            setattr(node, field, text)
        if not reads_docstrings:
            _remove_docstrings(tree)
        dumps = [ast.dump(statement, include_attributes=False) for statement in tree.body]
        forms[module] = list(zip(labels, dumps, strict=True))
    return forms


def _without_docstring(body: list[ast.stmt]) -> list[ast.stmt]:
    first = body[0] if body else None
    is_docstring = (
        isinstance(first, ast.Expr) and isinstance(first.value, ast.Constant) and isinstance(first.value.value, str)
    )
    return body[1:] if is_docstring else body


def _statement_labels(body: list[ast.stmt]) -> list[str]:
    return [
        s.name if isinstance(s, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)) else f"statement {k}"
        for k, s in enumerate(body, 1)
    ]


DOCSTRING_READERS = frozenset({"__doc__", "getdoc", "shortDescription"})


def _reads_docstrings(tree: ast.Module) -> bool:
    """Whether the module's code names __doc__, getdoc (inspect.getdoc) or shortDescription (unittest's verbose
    output), as a name or an attribute: its docstrings are then values the program reads (break-it P-E2)."""
    return any(
        (isinstance(node, ast.Name) and node.id in DOCSTRING_READERS)
        or (isinstance(node, ast.Attribute) and node.attr in DOCSTRING_READERS)
        for node in ast.walk(tree)
    )


# The words that make a comment a directive Python or a tool reads (break-it P-E1): FIX-ROUND.md's list plus the
# suppression grammar's git grep patterns (gate/runner/suppressions.py PREFILTER) but Go's "line ", which in a Python
# comment is prose.
DIRECTIVE_WORDS = ("noqa", "type:", "pragma", "fmt:", "isort:", "ruff:", "mypy:", "pyright:")
CODING_COMMENT = re.compile(r"^[ \t\f]*#.*?coding[:=][ \t]*[-\w.]+", re.ASCII)


def _directive_comments(text: str) -> list[str]:
    """The module's comments Python or a tool reads, in order: a #! comment on line 1, a coding comment (PEP 263) on
    line 1 or 2, and every comment holding a directive word or a suppression pattern."""
    from gate.runner import suppressions

    words = DIRECTIVE_WORDS + tuple(w for w in suppressions.PREFILTER if w != "line ")
    lines = text.split("\n")  # as tokenize counts lines; str.splitlines also splits on U+2028 and a form feed
    found: list[str] = []
    for token in tokenize.generate_tokens(io.StringIO(text).readline):
        if token.type != tokenize.COMMENT:
            continue
        line, column = token.start
        is_shebang = line == 1 and column == 0 and token.string.startswith("#!")
        is_coding = line <= 2 and CODING_COMMENT.match(lines[line - 1]) is not None
        held = any(w in token.string for w in words) or suppressions.NOQA.search(token.string) is not None
        if is_shebang or is_coding or held:
            found.append(token.string)
    return found


def _directive_comment_difference(before: str, after: str, rmap: RenameMap) -> str:
    """The first directive comment the rename changed beyond renaming (break-it P-E1): "" when both sides hold the
    same number and each pair is equal or passes the token rule with the text outside the runs equal byte for byte."""
    from gate.bench import rename_pairing

    pairs = rename_pairing.rename_pairs(rmap)
    old, new = _directive_comments(before), _directive_comments(after)
    for k in range(max(len(old), len(new))):
        if k >= len(old) or k >= len(new):
            return f"directive comment {k + 1}"
        if old[k] == new[k]:
            continue
        _, renamed = rename_pairing.token_rule(old[k], new[k], pairs)
        if not renamed or _outside_runs(old[k]) != _outside_runs(new[k]):
            return f"directive comment {k + 1}"
    return ""


def _outside_runs(comment: str) -> list[str]:
    """The comment's text between its identifier runs, before the first and after the last, byte for byte."""
    from gate.bench import rename_pairing

    _, between = rename_pairing._split_identifier_runs(comment)
    return [comment[span.start : span.end] for span in between]


def _remove_docstrings(tree: ast.Module) -> None:
    """The first statement of the module's, every class's and every function's body when it is a string constant."""
    for node in ast.walk(tree):
        if isinstance(node, (ast.Module, ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)):
            node.body = _without_docstring(node.body)


class _Rewrites:
    """One module's rewrites to symbolic keys: (node, field, key) for every name, resolved or unresolved attribute,
    def and class name, parameter, import, global and except name, and every keyword the map renames (§3.3-§3.5), a
    class pattern's too."""

    def __init__(
        self,
        index: dict[str, PyModule],
        module: str,
        spellings: dict[Binding, str],
        moves: dict[str, str],
        hierarchy: Hierarchy,
    ) -> None:
        self.index = index
        self.module = module
        self.spellings = spellings
        self.moves = moves
        self.hierarchy = hierarchy
        self.found: list[tuple[ast.AST, str, str]] = []
        # A renamed member's old spelling → its new one: an unresolved ?.m and a replace(…, m=…) rename with it.
        self.members = {b.name: to for b, to in spellings.items() if _is_class_member(hierarchy, b)}

    def key(self, reference: Reference) -> str:
        match reference:
            case Binding():
                module, _, rest = binding_key(self.index, reference, self.spellings).partition(":")
                return f"{self.moves.get(module, module)}:{rest}"
            case RepoModule():
                return self.moves.get(reference.module, reference.module)
            case Unresolved(spelling=spelling, kind="attribute"):
                return self.members.get(spelling, spelling)
            case Unresolved(spelling=spelling):
                return spelling

    def collect(self) -> list[tuple[ast.AST, str, str]]:
        refs = references(self.index, self.module, self.hierarchy)
        for node, reference in refs.items():
            self.found.append((node, "id" if isinstance(node, ast.Name) else "attr", self.key(reference)))
        for statement in self.index[self.module].tree.body:
            self.walk(statement, (), "module")
        from gate.bench import rename_members

        imports = rename_members._external_imports(self.index, self.index[self.module].tree)
        for node in ast.walk(self.index[self.module].tree):
            if isinstance(node, ast.Call):
                is_replace = rename_members._qualified(node.func, imports) == "dataclasses.replace" or (
                    isinstance(node.func, ast.Attribute) and node.func.attr == "_replace"
                )
                self.keywords(node, refs, is_replace)
            elif isinstance(node, ast.MatchClass):
                node.kwd_attrs = [self.pattern_keyword(refs.get(node.cls), name) for name in node.kwd_attrs]
        return self.found

    def pattern_keyword(self, cls: Reference | None, name: str) -> str:
        """A class pattern's keyword, which reads the attribute name: the member of the repo class cls resolves to; of
        any other class (an untyped one, a base that lacks it, object) an unresolved ?.name, renamed with the member
        (P-E9)."""
        member = self.hierarchy.lookup(cls, name) if isinstance(cls, Binding) and self.hierarchy.is_class(cls) else None
        return self.spellings.get(member, name) if member else self.members.get(name, name)

    def bound(self, path: tuple[str, ...], kind: str, name: str) -> Binding:
        """The binding a name has in the scope at path: kind "function" (a def's own scope), "class" or "module"."""
        if kind == "function":
            return Binding(self.module, path, name, 0)
        return Binding(self.module, path, name)

    def walk(self, node: ast.AST, path: tuple[str, ...], kind: str) -> None:
        match node:
            case ast.FunctionDef() | ast.AsyncFunctionDef() | ast.ClassDef():
                self.found.append((node, "name", self.key(Binding(self.module, path, node.name))))
                inner = (*path, node.name)
                if not isinstance(node, ast.ClassDef):
                    arguments = node.args
                    for argument in (
                        *arguments.posonlyargs,
                        *arguments.args,
                        arguments.vararg,
                        *arguments.kwonlyargs,
                        arguments.kwarg,
                    ):
                        if argument is not None:
                            self.found.append((argument, "arg", self.key(self.bound(inner, "function", argument.arg))))
                for child in ast.iter_child_nodes(node):
                    self.walk(child, inner, "class" if isinstance(node, ast.ClassDef) else "function")
                return
            case ast.Lambda():
                return  # a lambda's parameters keep their spelling (never renamed: §3.5)
            case ast.Import():
                for alias in node.names:
                    self.found.append((alias, "name", self.dotted(alias.name)))
            case ast.ImportFrom():
                self.from_import(node)
            case ast.Global():
                node.names = [self.key(Binding(self.module, (), name)) for name in node.names]
            case ast.ExceptHandler(name=str(name)):
                self.found.append((node, "name", self.key(self.bound(path, kind, name))))
        for child in ast.iter_child_nodes(node):
            self.walk(child, path, kind)

    def dotted(self, name: str) -> str:
        """An imported module's dotted name, moved when a files[] entry moves it or a package prefix of it."""
        for module, target in self.moves.items():
            if name == module or name.startswith(module + "."):
                return target + name[len(module) :]
        return name

    def from_import(self, node: ast.ImportFrom) -> None:
        if node.level or not node.module:
            return
        base = node.module
        self.found.append((node, "module", self.dotted(base)))
        for alias in node.names:
            if f"{base}.{alias.name}" in self.index:
                self.found.append((alias, "name", self.dotted(f"{base}.{alias.name}").rpartition(".")[2]))
            else:
                to = self.spellings.get(Binding(base, (), alias.name), alias.name)
                own = Binding(self.module, (), alias.name)
                if to != alias.name and not alias.asname and self._taken(own, to):
                    continue  # the importer's own name of that spelling: not a rename, so the import differs
                self.found.append((alias, "name", to))

    def reimported(self, callee: Reference | None) -> tuple[Reference | None, bool]:
        """The object a module's own from-import binds the name to, through any number of modules (D-REIMPORT), and
        whether each module binds the name by that import alone: a keyword of an uncertain callee differs either way."""
        seen: set[Binding] = set()
        is_certain = True
        while isinstance(callee, Binding) and callee not in seen and (target := self.hierarchy._reexported(callee)):
            seen.add(callee)
            is_certain = is_certain and _reimports(self.index, self.index[callee.module]).get(callee.name) == target
            callee = target
        return callee, is_certain

    def _taken(self, own: Binding, to: str) -> bool:
        return _spelled_again(self.index[self.module], own, to, self.spellings)

    def keywords(self, call: ast.Call, refs: dict[ast.expr, Reference], is_replace: bool) -> None:
        """A keyword the map renames: a parameter of the function the callee resolves to; a field (or an __init__
        parameter) of the class it resolves to; a renamed member's old spelling in a call is_replace marks, one to
        dataclasses.replace through the module's imports or to an attribute ._replace (fix round P-E8): any other
        callee spelled replace keeps its keywords."""
        callee, is_certain = self.reimported(refs.get(call.func))
        for argument in call.keywords:
            if argument.arg is None:
                continue
            to = ""
            if is_replace:
                to = self.members.get(argument.arg, "")
            if not to and isinstance(callee, Binding) and self.hierarchy.is_class(callee):
                member = self.hierarchy.lookup(callee, argument.arg)
                init = self.hierarchy.lookup(callee, "__init__")
                to = self.spellings.get(member, "") if member else ""
                if not to and init is not None:
                    to = self.spellings.get(Binding(init.module, (*init.scope, init.name), argument.arg, 0), "")
            elif not to and isinstance(callee, Binding) and callee.holder < 0:
                to = self.spellings.get(Binding(callee.module, (*callee.scope, callee.name), argument.arg, 0), "")
            if to:
                self.found.append((argument, "arg", to if is_certain else f"{argument.arg} or {to}"))


# §2.4a's new-name refusal by scope, rules 1-4, for Python (symtable scopes, Python's own rules): over the before side
# with the whole map applied, so a swap or a chain is judged on its result. Members follow §3.4 (rename_members).


def scope_refusals(index: dict[str, PyModule], rmap: RenameMap, resolved: list[tuple[int, Binding]]) -> list[str]:
    """Every resolved entry that is not a class member: refused where its new spelling N is bound, under the map, by
    another object in its own scope (rule 1), in a function, lambda or generator scope inside it (rule 2), in an
    enclosing function scope or the module scope with its imports (rule 3), or is a builtin (rule 4)."""
    spellings = {binding: rmap.py[i].to for i, binding in resolved}
    hierarchy = Hierarchy(index)
    refused: list[str] = []
    for i, binding in resolved:
        owner = Binding(binding.module, binding.scope[:-1], binding.scope[-1]) if binding.scope else None
        if binding.holder < 0 and owner is not None and hierarchy.is_class(owner):
            continue
        new = spellings[binding]
        module = index[binding.module]
        key = binding_key(index, binding, {})
        scopes = _scope_chain(module, binding)
        if scopes is None:
            continue
        own, inside, enclosing = scopes
        for relation, tables in ((SAME_SCOPE, [own]), (INSIDE_SCOPE, inside), (ENCLOSING_SCOPE, enclosing)):
            line = _declared(module, tables, new, binding, spellings)
            if line:
                refused.append(f'py[{i}]: "{new}" is declared at {module.path}:{line} {relation} {key}')
        if hasattr(builtins, new):
            refused.append(f'py[{i}]: "{new}" is predeclared')
    return refused


type _ScopedTable = tuple[symtable.SymbolTable, tuple[str, ...], int]


def _scope_chain(
    module: PyModule, binding: Binding
) -> tuple[_ScopedTable, list[_ScopedTable], list[_ScopedTable]] | None:
    """The binding's own scope, the function scopes inside it (through classes, which do not enclose), and the scopes
    enclosing it (functions and the module; classes do not enclose), each with its scope path and holder."""
    function = symbol_table_at(module.table, binding.scope)
    if function is None:
        return None
    if binding.holder > 0:
        own: _ScopedTable = (_binding_scopes(function)[binding.holder], binding.scope, binding.holder)
    else:
        own = (function, binding.scope, 0 if binding.scope else -1)
    inside: list[_ScopedTable] = []
    pending = [(c, binding.scope) for c in own[0].get_children()]
    while pending:
        table, path = pending.pop()
        kind = table.get_type()
        named = table.get_name() not in CHILD_SCOPE_NAMES and kind in DEFINITION_SCOPE_TYPES
        inner = (*path, table.get_name()) if named else path
        if kind == symtable.SymbolTableType.FUNCTION:
            inside.append((table, inner, 0 if named else 1))
        elif kind == symtable.SymbolTableType.TYPE_PARAMETERS:
            inside.append((table, inner, -1))
        pending.extend((c, inner) for c in table.get_children())
    enclosing: list[_ScopedTable] = []
    if binding.holder > 0:
        enclosing.append((function, binding.scope, 0))
    for k in range(len(binding.scope) - 1, -1, -1):
        table = symbol_table_at(module.table, binding.scope[:k])
        if table is None:
            continue
        # a generic def's or class's type parameters enclose it, its methods included (a class does not)
        enclosing.extend((t, binding.scope[:k], -1) for t in _type_parameter_scopes(table, binding.scope[k])[:1])
        if table.get_type() != symtable.SymbolTableType.CLASS:
            enclosing.append((table, binding.scope[:k], 0 if k else -1))
    return own, inside, enclosing


def _declared(
    module: PyModule, tables: list[_ScopedTable], new: str, binding: Binding, spellings: dict[Binding, str]
) -> int:
    """The line of the first object other than binding that one of the tables binds and the map spells new; 0 when
    none."""
    for table, path, holder in tables:
        for symbol in table.get_symbols():
            name = symbol.get_name()
            children = _named_children(table, name)
            if not (symbol.is_assigned() or symbol.is_imported() or symbol.is_parameter() or children):
                continue
            if holder < 0 or children:
                other = Binding(module.module, path, name)
            elif table.get_name() in CHILD_SCOPE_NAMES:
                other = Binding(module.module, path, name, max(holder, 1))
            else:
                other = Binding(module.module, path, name, 0)
            if spellings.get(other, name) != new or (other.module, other.scope, other.name) == (
                binding.module,
                binding.scope,
                binding.name,
            ):
                continue
            return children[0].get_lineno() if children else _binding_line(module.tree, table, name)
    return 0


def _binding_line(tree: ast.Module, table: symtable.SymbolTable, name: str) -> int:
    """The line of the first statement that binds name at or after the scope's first line (the scope's own line when
    none is found)."""
    start = table.get_lineno()
    lines = []
    for node in ast.walk(tree):
        line = getattr(node, "lineno", 0)
        if line < start:
            continue
        stored = isinstance(node, ast.Name) and node.id == name and isinstance(node.ctx, ast.Store)
        imported = isinstance(node, (ast.Import, ast.ImportFrom)) and any(
            (a.asname or a.name.partition(".")[0]) == name for a in node.names
        )
        if stored or imported or (isinstance(node, ast.arg) and node.arg == name):
            lines.append(line)
    return min(lines) if lines else start


# The command line (design note §3.1): `python3.15 -I -B <proof-worktree>/gate/bench/renamecheck.py <map.json>
# <before-rev> [<after-rev>]` with the repo under test as the working directory. The after side is <after-rev>, or the
# work tree when it is absent. The adapter is git: rev-parse, diff --name-only --no-renames -z, ls-tree or ls-files -z,
# and show; no worktree (Python needs no build). Every line is printed with "renamecheck: " (§2.12): the refusals then
# "refused" (exit 2), the differences (exit 1), else the linked, checked and read lines and the counts (exit 0). A
# revision that names no commit or a git failure prints on stderr with exit 2, as any other exception does.

USAGE = "usage: renamecheck.py <map.json> <before-rev> [<after-rev>]"
MAP_NOT_IN_COMMIT_REFUSAL = "the map is not in the commit"
GIT_TIMEOUT_S = 60.0
ABSENT_MODE = "000000"  # git's mode of a path a side does not have
REPLACEMENT_CHARACTER = "\ufffd"  # what a byte that is not UTF-8 decodes to


class GitFailure(Exception):
    """A git command that failed: exit 2, its first line of output on stderr."""


def _git(repo: str, *args: str) -> str:
    """git's stdout in repo, run in a session of its own with its output in files; a failure is a GitFailure."""
    from gate.bench import gorun

    result = gorun.run(["git", *args], cwd=repo, timeout_s=GIT_TIMEOUT_S)
    if result.exit != 0 or result.timed_out:
        reason = "killed by the wall clock" if result.timed_out else f"exit {result.exit}"
        first = (result.stderr.strip().splitlines() or result.stdout.strip().splitlines() or [""])[0]
        raise GitFailure(f"git {args[0]} {' '.join(args[1:])}: {reason}: {first}")
    return result.stdout


def _git_paths(repo: str, *args: str) -> list[str]:
    """The NUL-separated paths git prints, sorted."""
    return sorted(p for p in _git(repo, *args).split("\0") if p)


def _changed_paths(repo: str, before: str, after: str) -> frozenset[str]:
    """Every path git diff names between the sides (renames off, both sides' names); for the work tree, its
    untracked files that are not ignored too."""
    changed = _git_paths(repo, "diff", "--name-only", "--no-renames", "-z", before, *([after] if after else []))
    if not after:
        changed += _git_paths(repo, "ls-files", "-z", "--others", "--exclude-standard")
    return frozenset(changed)


def _mode_refusals(repo: str, before: str, after: str) -> list[str]:
    """Every path on both sides whose git mode differs (an exec bit, a symlink), in path order: the texts alone do not
    show it (D-MODE). An added or deleted path has one mode, 000000 on the other side."""
    fields = _git(repo, "diff", "--raw", "--no-renames", "-z", before, *([after] if after else [])).split("\0")
    modes = {path: meta.lstrip(":").split(" ")[:2] for meta, path in zip(fields[::2], fields[1::2], strict=False)}
    return [
        f"{path}: its mode changed ({old} → {new}); a rename never changes one"
        for path, (old, new) in sorted(modes.items())
        if old != new and ABSENT_MODE not in (old, new)
    ]


def _side_texts(repo: str, rev: str, changed: frozenset[str], *, every_text: bool = False) -> dict[str, str]:
    """Every tracked .py file and every changed path present at rev (git show), or in the work tree when rev is "";
    with every_text (the after side, which the leftover scan reads), every other tracked file too, except one whose
    bytes are not UTF-8 text: it cannot hold a spelling a person reads, and it is listed nowhere."""
    if rev:
        tracked = set(_git_paths(repo, "ls-tree", "-r", "-z", "--name-only", rev))
        texts = {}
        for path in sorted(tracked):
            if path.endswith(".py") or path in changed:
                texts[path] = _git(repo, "show", f"{rev}:{path}")
            elif every_text and REPLACEMENT_CHARACTER not in (text := _git(repo, "show", f"{rev}:{path}")):
                texts[path] = text  # git's output was decoded with replacement: U+FFFD marks bytes that are not UTF-8
        return texts
    tracked = set(_git_paths(repo, "ls-files", "-z"))
    texts = {}
    for path in sorted(tracked | changed):
        full = os.path.join(repo, *path.split("/"))
        if not (path.endswith(".py") or path in changed or every_text) or not os.path.isfile(full):
            continue
        with open(full, "rb") as f:
            data = f.read()
        if path.endswith(".py") or path in changed:
            texts[path] = data.decode("utf-8", errors="replace")
            continue
        try:
            texts[path] = data.decode("utf-8")
        except UnicodeDecodeError:
            continue
    return texts


def _load_after_map(
    repo: str, map_path: str, before: str, after: str, changed: frozenset[str]
) -> tuple[RenameMap | None, list[str]]:
    """The map read from the after side and loaded; the refusals are its own error (§1.3) and "the map is not in the
    commit" when the after side does not add it: absent there, present at before, or not among the changed paths."""
    data: bytes | None = None
    if not after:
        full = os.path.join(repo, *map_path.split("/"))
        if os.path.isfile(full):
            with open(full, "rb") as f:
                data = f.read()
    elif _git_paths(repo, "ls-tree", "-z", "--name-only", after, "--", map_path):
        data = _git(repo, "show", f"{after}:{map_path}").encode("utf-8")
    rmap: RenameMap | None = None
    refused: list[str] = []
    if data is not None:
        try:
            rmap = load_map(map_path, data)
        except MapError as e:
            refused.append(str(e))
    at_before = _git_paths(repo, "ls-tree", "-z", "--name-only", before, "--", map_path)
    if data is None or at_before or map_path not in changed:
        refused.append(MAP_NOT_IN_COMMIT_REFUSAL)
    return rmap, refused


def rename_verdict(repo: str, map_path: str, before: str, after: str) -> Verdict:
    """Both revisions verified, the map loaded from the after side, and, when it loads, the after side adds it and no
    path's mode changes (a symlink's text is its target's path, so nothing of it is compared), the two sides compared
    under it."""
    for rev in (before, after):
        if rev:
            _git(repo, "rev-parse", "--verify", f"{rev}^{{commit}}")
    changed = _changed_paths(repo, before, after)
    rmap, refused = _load_after_map(repo, map_path, before, after, changed)
    refused += _mode_refusals(repo, before, after)
    if refused or rmap is None:
        return Verdict(tuple(refused), (), (), (), 0, 0, 0)
    before_texts = _side_texts(repo, before, changed)
    return compare(before_texts, _side_texts(repo, after, changed, every_text=True), rmap, changed)


def verdict_lines(verdict: Verdict) -> tuple[int, list[str]]:
    """The exit code and the lines of a verdict, each prefixed "renamecheck: " (§2.12)."""
    if verdict.refused:
        code, lines = 2, [*verdict.refused, "refused"]
    elif verdict.differ:
        code, lines = 1, list(verdict.differ)
    else:
        counts = (
            f"{verdict.modules} modules, {verdict.statements} statements equal; "
            f"{verdict.renamed} objects renamed ({len(verdict.linked)} linked)"
        )
        code, lines = 0, [*verdict.linked, *verdict.checked, *verdict.read, counts]
    return code, [f"renamecheck: {line}" for line in lines]


def main(argv: Sequence[str]) -> int:
    """The command line; run through the package import (gate.bench.renamecheck), never a __main__ copy, so the rule
    modules and this one share one Binding class."""
    signal.signal(signal.SIGCHLD, signal.SIG_DFL)
    from gate import term

    term.install()
    try:
        if not 2 <= len(argv) <= 3:
            print(USAGE, file=sys.stderr, flush=True)
            return 2
        after = argv[2] if len(argv) == 3 else ""
        code, lines = verdict_lines(rename_verdict(os.getcwd(), posixpath.normpath(argv[0]), argv[1], after))
    except GitFailure as e:
        print(f"renamecheck: {e}", file=sys.stderr, flush=True)
        return 2
    except BaseException as e:  # every other failure, a stop included, is exit 2 with its reason
        print(f"renamecheck: internal error: {type(e).__name__}: {e}", file=sys.stderr, flush=True)
        raise SystemExit(2) from e
    for line in lines:
        print(line, flush=True)
    return code


if __name__ == "__main__":
    # -I keeps the script's directory and the working directory off sys.path: this tree's root goes first by hand, so
    # gate.bench resolves to the pinned proof tree, never to the repo under test (DA-10).
    sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
    from gate.bench import renamecheck as package_copy

    sys.exit(package_copy.main(sys.argv[1:]))
