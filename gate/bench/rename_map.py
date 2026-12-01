"""The rename map's loader (S1.1c-12 design note v4 §1.3): one commit's rename map,
docs/sprints/s1-1c-12-renames/<lane>-<n>.json (§1.2), parsed and validated by rules 1 to 13 in order. It gives the
same verdict and the same message as the Go loader (tools/astequal/rmap.go, rmapcheck.go) for every input; the shared
fixtures under tools/astequal/testdata/renamemap/ hold both to it (§1.4). Every error is MapError("map <name>:
<message>"). Standard library only; it imports nothing from `gate` (a leaf, §3.1).

The loaders may differ only on non-ASCII text: identifiers (Python's str.isidentifier against Go's
token.IsIdentifier), an upper-case first letter and the quoting of a message's %q use each language's Unicode
tables."""

import dataclasses
import json.decoder
import keyword
import re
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
