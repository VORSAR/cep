"""The rename map's loader (S1.1c-12 design note v4 §1.3): one commit's rename map,
docs/sprints/s1-1c-12-renames/<lane>-<n>.json (§1.2), parsed and validated by rules 1 to 13 in order. It gives the
same verdict and the same message as the Go loader (tools/astequal/rmap.go, rmapcheck.go) for every input; the shared
fixtures under tools/astequal/testdata/renamemap/ hold both to it (§1.4). Every error is MapError("map <name>:
<message>"). Standard library only; it imports nothing from `gate` (a leaf, §3.1).

The loaders may differ only on non-ASCII text: identifiers (Python's str.isidentifier against Go's
token.IsIdentifier), an upper-case first letter and the quoting of a message's %q use each language's Unicode
tables."""

import ast
import dataclasses
import json.decoder
import keyword
import re
import symtable
import unicodedata
from collections.abc import Callable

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
        _check_something,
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
class _Number:
    """A JSON number's source text."""

    text: str


class _NotJSON(Exception):
    pass


class _DuplicateKey(Exception):
    pass


@dataclasses.dataclass
class _Object:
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
        n = _atoi(v.text) if isinstance(v, _Number) else None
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


def _atoi(text: str) -> int | None:
    if not re.fullmatch(r"[-+]?[0-9]+", text, flags=re.ASCII):
        return None
    n = int(text) if len(text) <= 20 else INT64_MAX + 1
    return n if INT64_MIN <= n <= INT64_MAX else None


def _skip(s: str, i: int) -> int:
    while i < len(s) and s[i] in _WHITESPACE:
        i += 1
    return i


def _scalar(s: str, i: int) -> tuple[object, int]:
    """The string, number or literal at s[i]; raises _NotJSON."""
    c = s[i] if i < len(s) else ""
    if c == '"':
        try:
            value, end = json.decoder.scanstring(s, i + 1, True)
        except ValueError as err:
            raise _NotJSON(f"{err}") from None
        if any("\ud800" <= ch <= "\udfff" for ch in value):
            raise _NotJSON(f"invalid surrogate escape in the string at offset {i}")
        return value, end
    if m := _NUMBER.match(s, i):
        end = m.end()
        if end < len(s) and s[end] not in _END_OF_VALUE:
            raise _NotJSON(f"invalid character {s[end]!r} after a number at offset {end}")
        return _Number(m.group()), end
    for text, value in _LITERALS:
        if s.startswith(text, i):
            end = i + len(text)
            if end < len(s) and s[end] not in _END_OF_VALUE:
                raise _NotJSON(f"invalid character {s[end]!r} after a literal at offset {end}")
            return value, end
    if not c:
        raise _NotJSON("unexpected end of input")
    raise _NotJSON(f"invalid character {c!r} at the start of a value at offset {i}")


def _value(s: str, i: int) -> tuple[object, int]:
    """The JSON value at s[i] (after whitespace), iteratively so nesting is bounded by MAX_DEPTH, not the stack."""
    root: list[object] = []
    stack: list[tuple[object, str]] = []  # (the open container, the key its next value goes under)
    i = _skip(s, i)
    while True:
        c = s[i] if i < len(s) else ""
        if c in "{[":
            if len(stack) >= MAX_DEPTH:
                raise _NotJSON(f"exceeded max depth at offset {i}")
            container: object = _Object() if c == "{" else []
            i = _skip(s, i + 1)
            close = "}" if c == "{" else "]"
            if i < len(s) and s[i] == close:
                value: object = container
                i += 1
            else:
                key = ""
                if isinstance(container, _Object):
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
            if isinstance(parent, _Object):
                parent.keys.append(key)
                parent.vals[key] = value
            else:
                assert isinstance(parent, list)
                parent.append(value)
            i = _skip(s, i)
            c = s[i] if i < len(s) else ""
            close = "}" if isinstance(parent, _Object) else "]"
            if c == ",":
                i = _skip(s, i + 1)
                if isinstance(parent, _Object):
                    next_key, i = _read_key(s, i, parent)
                    stack[-1] = (parent, next_key)
                break
            if c == close:
                stack.pop()
                value = parent
                i += 1
                continue
            raise _NotJSON(f"expected ',' or {close!r} at offset {i}")
        i = _skip(s, i)


def _read_key(s: str, i: int, obj: object) -> tuple[str, int]:
    """An object's next key at s[i] and the offset after its ':' and whitespace; a repeated key is refused here."""
    if i >= len(s) or s[i] != '"':
        raise _NotJSON(f"expected a string for an object name at offset {i}")
    key, i = _scalar(s, i)
    assert isinstance(key, str) and isinstance(obj, _Object)
    if key in obj.vals:
        raise _DuplicateKey(key)
    i = _skip(s, i)
    if i >= len(s) or s[i] != ":":
        raise _NotJSON(f"expected ':' after an object name at offset {i}")
    return key, _skip(s, i + 1)


def _next_token_valid(s: str, i: int) -> bool:
    """Whether the text at s[i] starts a JSON token Go's ReadToken would return without error."""
    if s[i] in "{[":
        return True
    try:
        _scalar(s, i)
    except _NotJSON:
        return False
    return True


def _decode_map(data: bytes) -> tuple[_Object | None, str]:
    """Rule 1: UTF-8 JSON, one top-level object, no duplicate key at any depth."""
    try:
        s = data.decode("utf-8")
    except UnicodeDecodeError:
        return None, "not JSON: invalid UTF-8"
    try:
        v, i = _value(s, 0)
        i = _skip(s, i)
        if i < len(s):
            if _next_token_valid(s, i):
                return None, "not JSON: more than one top-level value"
            raise _NotJSON(f"invalid character {s[i]!r} after the top-level value at offset {i}")
    except _DuplicateKey as err:
        return None, f"duplicate key {_go_quote(str(err.args[0]))}"
    except _NotJSON as err:
        return None, f"not JSON: {err}"
    if not isinstance(v, _Object):
        return None, "the top level is not an object"
    return v, ""


def _go_quote(s: str) -> str:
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


def _check_top_keys(top: _Object) -> str:
    """Rule 2."""
    for k in top.keys:
        if k not in ("schema", "commit") and k not in MAP_LISTS:
            return f"unknown key {_go_quote(k)}"
    schema = top.vals.get("schema")
    if not isinstance(schema, _Number) or schema.text != "1":
        return "schema must be 1"
    return ""


def _check_commit(top: _Object) -> str:
    """Rule 3; only "\\n" breaks the line."""
    commit = top.vals.get("commit")
    if not isinstance(commit, str) or commit == "" or "\n" in commit:
        return "commit must be one non-empty line"
    return ""


def _check_lists(top: _Object) -> str:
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
    if not isinstance(v, _Object):
        return "not an object"
    required, optional = _entry_schema(name, v)
    if name == "kept" and required[1] == "net" and v.has("line"):
        return "a nets.json kept names net, field and index, not a line"
    return _check_entry_keys(v, required, optional)


def _check_entry_keys(e: _Object, required: tuple[str, ...], optional: tuple[str, ...]) -> str:
    """No unknown key (in source order), every required key (in §1.2's order), then each value's type (in source
    order)."""
    for k in e.keys:
        if k not in required and k not in optional:
            return f"unknown key {_go_quote(k)}"
    for k in required:
        if not e.has(k):
            return f"missing {_go_quote(k)}"
    for k in e.keys:
        if msg := _check_value_type(k, e.vals[k]):
            return msg
    return ""


def _entry_schema(name: str, e: _Object) -> tuple[tuple[str, ...], tuple[str, ...]]:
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


def _convert_map(top: _Object) -> RenameMap:
    go = tuple(
        GoRename(
            e.string("pkg"),
            e.string("object"),
            _parse_object(e.string("object")),
            e.string("to"),
            e.vals.get("unexport") is True,
        )
        for e in top.list("go")
    )
    py = tuple(
        PyRename(e.string("module"), e.string("object"), _parse_object(e.string("object")), e.string("to"))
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


def _parse_object(obj: str) -> ObjectPath:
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
    n = _atoi(s)
    return -1 if n is None else n


# Rules 5 to 13, on the typed map.


def _check_something(m: RenameMap) -> str:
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
            return f"{_go_quote(s)} is not an identifier"
    if p.has_local:
        if not is_ident(p.local):
            return f"{_go_quote(p.local)} is not an identifier"
        if p.ordinal < 0:
            return f"@{p.ordinal_text} is not a declaration ordinal"
        for s in p.member:
            if not is_ident(s):
                return f"{_go_quote(s)} is not an identifier"
    if "." in to:
        return f"to renames one element; {_go_quote(to)} is dotted"
    if not is_ident(to):
        return f"{_go_quote(to)} is not an identifier"
    return ""


def _check_no_op(m: RenameMap) -> str:
    """Rule 8."""
    for i, g in enumerate(m.go):
        if g.to == g.path.last():
            return f"go[{i}]: {_go_quote(g.to)} renames nothing"
    for i, p in enumerate(m.py):
        if p.to == p.path.last():
            return f"py[{i}]: {_go_quote(p.to)} renames nothing"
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
    return f"{at}: {_go_quote(p)} is not a clean repo-relative path"


def _go_ext(p: str) -> str:
    """Go's path.Ext: the suffix from the final '.' in the final element; "" when it has none."""
    dot, slash = p.rfind("."), p.rfind("/")
    return p[dot:] if dot > slash else ""


def _go_dir(p: str) -> str:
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
        if _go_ext(f.from_) != _go_ext(f.to):
            return f"{at}: from and to differ in extension"
        if _go_ext(f.from_) == ".go" and _go_dir(f.from_) != _go_dir(f.to):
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
            return f"checked: {_go_quote(p)} listed twice"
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
            return f"scan: {_go_quote(p)} listed twice"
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


def _named_children(table: symtable.SymbolTable, name: str) -> list[symtable.SymbolTable]:
    """The class and function scopes table declares as name (a def or class statement), in source order."""
    return [
        c
        for c in table.get_children()
        if c.get_name() == name and c.get_type() in (symtable.SymbolTableType.CLASS, symtable.SymbolTableType.FUNCTION)
    ]


def _scope_table(top: symtable.SymbolTable, scope: tuple[str, ...]) -> symtable.SymbolTable | None:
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


def _resolve_scoped(module: PyModule, scope: tuple[str, ...]) -> Binding | None:
    """name, Class.member, func.inner and Class.method.inner."""
    parent_scope, name = scope[:-1], scope[-1]
    parent = _scope_table(module.table, parent_scope)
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


def _resolve_local(module: PyModule, entry: PyRename) -> tuple[Binding | None, str]:
    """<scope path>#local[@k]: the binding, or the refusal (without its py[<i>]: prefix)."""
    path = entry.path
    function = _scope_table(module.table, path.scope)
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
            binding = _resolve_scoped(module, entry.path.scope)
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
    function = _scope_table(index[binding.module].table, binding.scope)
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
