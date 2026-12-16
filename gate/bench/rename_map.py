"""The rename map's loader: one commit's rename map, parsed and validated in order by rules 1 to 13 and, for a
schema-2 map, by their schema-2 amendments and rules 14 to 21. A
schema-1 map lives under docs/sprints/s1-1c-12-renames/, a schema-2 map under docs/sprints/s1-1c-13-renames/ (MAP_DIRS);
a schema-1 map loads exactly as before schema 2 existed. It gives the same verdict and the same message as the Go loader
(tools/astequal/rmap.go, rmapcheck.go) for every input; the shared fixtures under tools/astequal/testdata/renamemap/
hold both to it. Every error is MapError("map <name>: <message>"). Standard library only; it imports nothing from
`gate` (a leaf).

The loaders may differ in two places only. On input that is not JSON, the message's `not JSON:` prefix is shared and
the detail after it is each decoder's own, on ASCII input too (the fixtures pin the prefix only). On non-ASCII text,
identifiers (Python's str.isidentifier against Go's token.IsIdentifier), an upper-case first letter and the quoting of
a message's %q use each language's Unicode tables."""

import ast
import dataclasses
import json.decoder
import keyword
import re
import typing
import unicodedata
from collections.abc import Callable, Collection, Mapping, Sequence

NETS_FILE = "gate/nets.json"
REGISTRY_FILE = "gate/registry.json"
LAW_FILE = "gate/law.json"

# The map's list keys, in the order rule 4 checks them; checked and scan are lists of strings.
MAP_LISTS = ("go", "py", "files", "packages", "literals", "edits", "kept", "scan", "text", "checked")

# The list keys only a schema-2 map may hold.
SCHEMA_2_LISTS = ("moves", "merges", "removed", "changed", "reshapes")

# The one directory a removal's or a body change's plant files live in.
PLANTS_DIR = "docs/sprints/s1-1c-13-plants/"


class MapDir(typing.NamedTuple):
    """A directory rename maps live in, the pattern of a map's file name there, and the schema its maps carry."""

    dir: str
    name: re.Pattern[str]
    schema: int


MAP_DIRS = (
    MapDir("docs/sprints/s1-1c-12-renames/", re.compile(r"(TG|TP|L[1-6]|X)-[1-9][0-9]*\.json"), 1),
    MapDir(
        "docs/sprints/s1-1c-13-renames/", re.compile(r"(TG|TP|TR|TS|G[1-6]|W2s|S4|P[1-5]|W3s|X)-[1-9][0-9]*\.json"), 2
    ),
)

# The history set: git pathspecs of the files that record the past and are never fixed for a leftover; a schema-2
# map's checked paths lie in it.
HISTORY = (
    ":(glob)docs/sprints/s[0-9]*.md",
    ":(glob)docs/sprints/s[0-9]*.json",
    ":(glob)docs/sprints/s[0-9]*/**",
    "docs/sprints/history.md",
    "docs/sprints/decisions.md",
    ":(glob)docs/reviews/**",
)

# A Python module in a moves entry: two or more dotted identifiers, so neither "." nor a Go directory is one.
PY_MODULE = re.compile(r"[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)+")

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

# The gate/nets.json fields a rename may edit; a schema-2 re-anchor may also edit a net's test selectors.
EDITABLE_FIELDS = ("find", "replace", "patch", "file", "pkg", "guards")
EDITABLE_FIELDS_2 = (*EDITABLE_FIELDS, "test", "subtest", "py")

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
    """One literals[] entry; line is 0 when absent, -1 when not a positive integer; test (schema 2) the ids of the
    tests that run the literal."""

    file: str
    line: int
    from_: str
    to: str
    test: tuple[str, ...] = ()


@dataclasses.dataclass(frozen=True)
class LawEdit:
    """One edits[] entry; line is 0 when absent, -1 when not a positive integer. from_ and to are both strings, or
    (schema 2, a min_wants edit) both integers."""

    file: str
    from_: str | int
    to: str | int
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
class Copy:
    """One moves[].copies[] entry: a declaration the moved code needs, copied from from_ to to."""

    from_: str
    to: str


@dataclasses.dataclass(frozen=True)
class Move:
    """One moves[] entry: Go directories and test object paths, or Python modules, bare names and <module>:<name>
    copies; qualifiers in source order; split the Python base classes a copy splits."""

    from_: str
    to: str
    decls: tuple[str, ...]
    qualifiers: tuple[tuple[str, str], ...] = ()
    copies: tuple[Copy, ...] = ()
    split: tuple[str, ...] = ()


@dataclasses.dataclass(frozen=True)
class Merge:
    """One merges[] entry: the copy kept and the copies dropped onto it."""

    keep: str
    drop: tuple[str, ...]


@dataclasses.dataclass(frozen=True)
class PlantException:
    """One proof.exceptions[] entry: an assertion unit no repository mutation can reach (<file>:<line>), and why."""

    unit: str
    reason: str


@dataclasses.dataclass(frozen=True)
class Proof:
    """A removed[] or changed[] entry's proof: its keys in source order, its plants (None when not an array of
    strings), its covered value ("" when not a string) and its exceptions (the object entries of the exceptions
    array; rules 17 and 18 judge the array as written, kept in exceptions_json)."""

    keys: tuple[str, ...]
    plants: tuple[str, ...] | None = None
    covered: str = ""
    exceptions: tuple[PlantException, ...] = ()
    exceptions_json: object = dataclasses.field(default=None, compare=False, repr=False)


@dataclasses.dataclass(frozen=True)
class Removal:
    """One removed[] entry."""

    id: str
    what: str
    proof: Proof


@dataclasses.dataclass(frozen=True)
class Change:
    """One changed[] entry; into is () when absent."""

    id: str
    finding: str
    proof: Proof
    into: tuple[str, ...] = ()


@dataclasses.dataclass(frozen=True)
class Reshape:
    """One reshapes[] entry: Go declarations moved between the _test.go files of one package directory. from_ and to
    are () when not a non-empty array of strings (rule 21 refuses them)."""

    dir: str
    from_: tuple[str, ...]
    to: tuple[str, ...]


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
    moves: tuple[Move, ...] = ()
    merges: tuple[Merge, ...] = ()
    removed: tuple[Removal, ...] = ()
    changed: tuple[Change, ...] = ()
    reshapes: tuple[Reshape, ...] = ()


def load_map(name: str, data: bytes) -> RenameMap:
    """Parse and validate a rename map; raises MapError("map <name>: <message>"). name places the map: under a
    MAP_DIRS directory its schema is that directory's."""
    m, msg = _parse_map(name, data)
    if msg:
        raise MapError(f"map {name}: {msg}")
    assert m is not None
    return m


def is_py_module(s: str) -> bool:
    """Whether a moves entry's from or to names a Python module rather than a Go directory."""
    return PY_MODULE.fullmatch(s) is not None


def starts_a_package(path: str, before: Collection[str], after: Mapping[str, str]) -> bool:
    """Whether a file a commit adds is a new package's __init__.py and holds a docstring at most, so that it changes
    nothing but that its directory is one: no file was in the directory, and no module has the package's name."""
    directory, _, name = path.rpartition("/")
    if name != "__init__.py" or path not in after or f"{directory}.py" in after:
        return False
    if any(other.startswith(directory + "/") for other in before):
        return False
    try:
        body = ast.parse(after[path]).body
    except SyntaxError:
        return False
    return not body or (len(body) == 1 and ast.get_docstring(ast.Module(body, []), clean=False) is not None)


def is_test_module(module: str) -> bool:
    """Whether a dotted module is a test module (rule 16.7): its file name, the last element, starts test_."""
    return module.rpartition(".")[2].startswith("test_")


def map_dir_of(name: str) -> MapDir | None:
    """The MAP_DIRS row whose directory holds name (as a repository path, or at the end of a longer one) and whose
    pattern matches its base name; None for a path in neither, which may carry either schema."""
    directory, _, base = name.rpartition("/")
    for row in MAP_DIRS:
        holds = directory + "/" == row.dir or (directory + "/").endswith("/" + row.dir)
        if holds and row.name.fullmatch(base):
            return row
    return None


def map_group(m: RenameMap) -> str:
    """The group of a loaded map (rule 19): "rename", "move", "split", "merge", "removal", "body change" or
    "re-anchor"; a schema-1 map is a rename."""
    if m.schema == 1:
        return "rename"
    if _is_reanchor(m):
        return "re-anchor"
    groups = _groups(m)
    return groups[0] if groups else "rename"


def _parse_map(name: str, data: bytes) -> tuple[RenameMap | None, str]:
    """The map rules in order; the first failing rule's message."""
    top, msg = _decode_map(data)
    if msg:
        return None, msg
    assert top is not None
    if msg := _check_top_keys(top, name):
        return None, msg
    schema = int(typing.cast(JSONNumber, top.vals["schema"]).text)
    if msg := _check_commit(top) or _check_lists(top, schema):
        return None, msg
    m = _convert_map(top, schema)
    rules: list[Callable[[RenameMap], str]] = [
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
    ]
    if schema == 2:
        rules += [
            _check_object_paths,
            _check_go_moves,
            _check_merges,
            _check_py_moves,
            _check_removed,
            _check_changed,
            _check_one_kind,
            _check_literal_tests,
            _check_reshapes,
        ]
    for rule in rules:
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


def _check_top_keys(top: JSONObject, name: str) -> str:
    """Rule 2: the keys, the schema, the schema-2 keys in a schema-1 map, and the schema the map's directory holds."""
    for k in top.keys:
        if k not in ("schema", "commit") and k not in MAP_LISTS and k not in SCHEMA_2_LISTS:
            return f"unknown key {go_quote(k)}"
    schema = top.vals.get("schema")
    if not isinstance(schema, JSONNumber) or schema.text not in ("1", "2"):
        return "schema must be 1 or 2"
    if schema.text == "1":
        for k in top.keys:
            if k in SCHEMA_2_LISTS:
                return f"{k} needs schema 2"
    row = map_dir_of(name)
    if row is not None and str(row.schema) != schema.text:
        return f"a map under {row.dir} is schema {row.schema}"
    return ""


def _check_commit(top: JSONObject) -> str:
    """Rule 3; only "\\n" breaks the line."""
    commit = top.vals.get("commit")
    if not isinstance(commit, str) or commit == "" or "\n" in commit:
        return "commit must be one non-empty line"
    return ""


def _check_lists(top: JSONObject, schema: int) -> str:
    """Rule 4: each list an array of objects (of strings for scan and checked) with exactly its keys; the schema-2
    lists after the schema-1 ones."""
    for name in (*MAP_LISTS, *SCHEMA_2_LISTS):
        if name not in top.vals:
            continue
        arr = top.vals[name]
        if not isinstance(arr, list):
            return f"{name} must be an array"
        for i, e in enumerate(arr):
            if msg := _check_entry(name, e, schema):
                return f"{name}[{i}]: {msg}"
    return ""


def _check_entry(name: str, v: object, schema: int) -> str:
    if name in ("scan", "checked"):
        return "" if isinstance(v, str) else "not a string"
    if not isinstance(v, JSONObject):
        return "not an object"
    required, optional = _entry_schema(name, v, schema)
    if name == "kept" and required[1] == "net" and v.has("line"):
        return "a nets.json kept names net, field and index, not a line"
    return _check_entry_keys(v, required, optional, lambda k, val: _check_value_type(name, k, val, v, schema))


def _check_entry_keys(
    e: JSONObject, required: tuple[str, ...], optional: tuple[str, ...], value_type: Callable[[str, object], str]
) -> str:
    """No unknown key (in source order), every required key (in the map form's order), then each value's type (in source
    order)."""
    for k in e.keys:
        if k not in required and k not in optional:
            return f"unknown key {go_quote(k)}"
    for k in required:
        if not e.has(k):
            return f"missing {go_quote(k)}"
    for k in e.keys:
        if msg := value_type(k, e.vals[k]):
            return msg
    return ""


def _entry_schema(name: str, e: JSONObject, schema: int) -> tuple[tuple[str, ...], tuple[str, ...]]:
    """A list entry's required and optional keys; kept has a source and a nets.json form."""
    match name:
        case "go":
            return ("pkg", "object", "to"), ("unexport",)
        case "py":
            return ("module", "object", "to"), ()
        case "files" | "packages":
            return ("from", "to"), ()
        case "literals":
            return ("file", "from", "to"), ("line", "test") if schema == 2 else ("line",)
        case "edits":
            return ("file", "from", "to"), ("net", "field", "pointer", "line")
        case "text":
            return ("file", "test", "why"), ("flag",)
        case "moves":
            return ("from", "to", "decls"), ("qualifiers", "copies", "split")
        case "merges":
            return ("keep", "drop"), ()
        case "removed":
            return ("id", "what", "proof"), ()
        case "changed":
            return ("id", "finding", "proof"), ("into",)
        case "reshapes":
            return ("dir", "from", "to"), ()
    if e.string("file") == NETS_FILE:
        return ("file", "net", "field", "index", "context"), ()
    return ("file", "line", "index", "text"), ()


def _is_strings(v: object, non_empty: bool) -> bool:
    return isinstance(v, list) and (bool(v) or not non_empty) and all(isinstance(x, str) for x in v)


def _is_count(v: object) -> bool:
    """A JSON integer of at least 0 (Go's strconv.Atoi on the number's text)."""
    if not isinstance(v, JSONNumber):
        return False
    n = _parse_int64(v.text)
    return n is not None and n >= 0


def _check_value_type(name: str, k: str, v: object, e: JSONObject, schema: int) -> str:
    """One entry value's JSON type; line and index are checked by rules 11 and 12."""
    if k == "unexport":
        return "" if v is True else "unexport must be true when present"
    if k in ("line", "index"):
        return ""
    if name == "edits" and schema == 2 and k in ("from", "to"):
        f, t = e.vals.get("from"), e.vals.get("to")
        if (isinstance(f, str) and isinstance(t, str)) or (_is_count(f) and _is_count(t)):
            return ""
        return "from and to must both be strings or both non-negative integers"
    match name, k:
        case "moves", "decls":
            return "" if _is_strings(v, False) else "decls must be an array of strings"
        case "moves", "qualifiers":
            ok = isinstance(v, JSONObject) and all(isinstance(x, str) for x in v.vals.values())
            return "" if ok else "qualifiers must be an object of strings"
        case "moves", "copies":
            return _check_copies(v)
        case "moves", "split":
            return "" if _is_strings(v, True) else "split must be a non-empty array of strings"
        case "merges", "drop":
            return "" if _is_strings(v, True) else "drop must be a non-empty array of strings"
        case "changed", "into":
            return "" if _is_strings(v, True) else "into must be a non-empty array of test ids"
        case "removed" | "changed", "proof":
            return "" if isinstance(v, JSONObject) else "proof must be an object"
        case "literals", "test":
            return "" if _is_strings(v, True) else "test must be a non-empty array of test ids"
        case "reshapes", "from" | "to":
            return ""  # rule 21 types them
    return "" if isinstance(v, str) else f"{k} must be a string"


def _check_copies(v: object) -> str:
    """moves[].copies: an array of objects with exactly from and to, both strings."""
    if not isinstance(v, list):
        return "copies must be an array"
    for j, c in enumerate(v):
        if not isinstance(c, JSONObject):
            return f"copies[{j}]: not an object"
        msg = _check_entry_keys(
            c, ("from", "to"), (), lambda k, val: "" if isinstance(val, str) else f"{k} must be a string"
        )
        if msg:
            return f"copies[{j}]: {msg}"
    return ""


# The typed map, from a top level that passed rules 1 to 4.


def _str_or_int(v: object) -> str | int:
    return int(v.text) if isinstance(v, JSONNumber) else v if isinstance(v, str) else ""


def _proof(v: object) -> Proof:
    if not isinstance(v, JSONObject):
        return Proof(())
    plants = v.vals.get("plants")
    exceptions = v.vals.get("exceptions")
    entries = exceptions if isinstance(exceptions, list) else []
    return Proof(
        tuple(v.keys),
        plants=tuple(typing.cast(list[str], plants)) if _is_strings(plants, False) else None,
        covered=v.string("covered"),
        exceptions=tuple(
            PlantException(x.string("unit"), x.string("reason")) for x in entries if isinstance(x, JSONObject)
        ),
        exceptions_json=exceptions,
    )


def _qualifiers(v: object) -> tuple[tuple[str, str], ...]:
    if not isinstance(v, JSONObject):
        return ()
    return tuple((k, v.string(k)) for k in v.keys)


def _convert_map(top: JSONObject, schema: int) -> RenameMap:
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
        LiteralEdit(e.string("file"), e.num("line", 1), e.string("from"), e.string("to"), tuple(e.list("test")))
        for e in top.list("literals")
    )
    edits = tuple(
        LawEdit(
            e.string("file"),
            _str_or_int(e.vals.get("from")),
            _str_or_int(e.vals.get("to")),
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
    moves = tuple(
        Move(
            e.string("from"),
            e.string("to"),
            tuple(e.list("decls")),
            qualifiers=_qualifiers(e.vals.get("qualifiers")),
            copies=tuple(Copy(c.string("from"), c.string("to")) for c in e.list("copies")),
            split=tuple(e.list("split")),
        )
        for e in top.list("moves")
    )
    return RenameMap(
        schema=schema,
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
        moves=moves,
        merges=tuple(Merge(e.string("keep"), tuple(e.list("drop"))) for e in top.list("merges")),
        removed=tuple(
            Removal(e.string("id"), e.string("what"), _proof(e.vals.get("proof"))) for e in top.list("removed")
        ),
        changed=tuple(
            Change(e.string("id"), e.string("finding"), _proof(e.vals.get("proof")), tuple(e.list("into")))
            for e in top.list("changed")
        ),
        reshapes=tuple(
            Reshape(e.string("dir"), _file_names(e.vals.get("from")), _file_names(e.vals.get("to")))
            for e in top.list("reshapes")
        ),
    )


def _file_names(v: object) -> tuple[str, ...]:
    """A reshapes entry's from or to: its names when a non-empty array of strings, else ()."""
    return tuple(typing.cast(list[str], v)) if _is_strings(v, True) else ()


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
    """Rule 5; schema 2 also proves a reshape, move, merge, removal or body change, a string-only commit and a
    re-anchor."""
    if m.go or m.py or m.files or m.packages:
        return ""
    if m.schema == 2 and (m.reshapes or m.moves or m.merges or m.removed or m.changed or m.literals):
        return ""
    if m.schema == 2 and m.edits and all(e.file == NETS_FILE for e in m.edits):
        return ""
    return "nothing to rename"


def _test_ids(m: RenameMap) -> list[str]:
    """Every test id the map names: removed, changed and their successors, and the literals' tests."""
    ids = [r.id for r in m.removed] + [c.id for c in m.changed]
    return ids + [t for c in m.changed for t in c.into] + [t for lit in m.literals for t in lit.test]


def _check_language(m: RenameMap) -> str:
    """Rule 6; a files entry's language is its from path's, a moves entry's its two sides', a test id's its prefix."""
    py_moves = [is_py_module(mv.from_) and is_py_module(mv.to) for mv in m.moves]
    go_moves = [not is_py_module(mv.from_) and not is_py_module(mv.to) for mv in m.moves]
    ids = _test_ids(m)
    is_go = bool(m.go or m.packages or m.reshapes or m.merges) or any(f.from_.endswith(".go") for f in m.files)
    is_go = is_go or any(go_moves) or any(t.startswith("go:") for t in ids)
    is_py = bool(m.py) or any(f.from_.endswith(".py") for f in m.files)
    is_py = is_py or any(py_moves) or any(t.startswith("py:") for t in ids)
    if is_go and is_py:
        return "a map renames in one language; split the commit"
    for i, (py, go) in enumerate(zip(py_moves, go_moves, strict=True)):
        if not py and not go:
            return f"moves[{i}]: from and to must both be Go directories or both Python modules"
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
        or _check_checked(m.checked, m.schema)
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


def _pathspec(spec: str) -> re.Pattern[str]:
    """A git pathspec as a regular expression over a repository path: under :(glob), * and ? never cross a '/', a
    leading **/ matches any directories and a trailing /** everything inside; a plain pathspec names a path and
    everything under it."""
    if not spec.startswith(":(glob)"):
        return re.compile(re.escape(spec) + "(?:/.*)?", re.DOTALL)
    pat, out, i = spec.removeprefix(":(glob)"), [], 0
    while i < len(pat):
        if pat.startswith("**/", i):
            out.append("(?:.*/)?")
            i += 3
        elif pat.startswith("/**", i) and i + 3 == len(pat):
            out.append("/.*")
            i += 3
        elif pat[i] == "*":
            out.append("[^/]*")
            i += 1
        elif pat[i] == "?":
            out.append("[^/]")
            i += 1
        elif pat[i] == "[" and "]" in pat[i:]:
            j = pat.index("]", i)
            out.append(pat[i : j + 1])
            i = j + 1
        else:
            out.append(re.escape(pat[i]))
            i += 1
    return re.compile("".join(out), re.DOTALL)


_HISTORY_PATTERNS = tuple(_pathspec(spec) for spec in HISTORY)


def in_pathspecs(path: str, specs: Sequence[str]) -> bool:
    """Whether git would match a repository path by one of the pathspecs (the :(glob) and plain forms _pathspec
    reads)."""
    return any(_pathspec(spec).fullmatch(path) for spec in specs)


def in_history(path: str) -> bool:
    """Whether a repository path lies in the history set."""
    return any(p.fullmatch(path) for p in _HISTORY_PATTERNS)


def _check_checked(checked: tuple[str, ...], schema: int) -> str:
    """A schema-1 map may check any .md file or a path under docs/sprints/ or docs/reviews/; a schema-2 map only a
    path in the history set."""
    seen: set[str] = set()
    for i, p in enumerate(checked):
        at = f"checked[{i}]"
        if not _clean_path(p):
            return _not_clean(at, p)
        if p in seen:
            return f"checked: {go_quote(p)} listed twice"
        if schema == 1:
            history = p.endswith(".md") or p.startswith("docs/sprints/") or p.startswith("docs/reviews/")
        else:
            history = in_history(p)
        if not history:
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


def _edit_target(e: LawEdit, fields: tuple[str, ...] = EDITABLE_FIELDS) -> str:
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
    if nets and e.field not in fields:
        return f"field {e.field} is not editable in a rename"
    return ""


def _is_reanchor(m: RenameMap) -> bool:
    """Whether every edit is on gate/nets.json and the map holds no rename, reshape, move, merge, removal or body
    change."""
    if not m.edits or any(e.file != NETS_FILE for e in m.edits):
        return False
    return not (m.go or m.py or m.files or m.packages or m.reshapes or m.moves or m.merges or m.removed or m.changed)


def _check_edits(m: RenameMap) -> str:
    """Rule 12's edits part; schema 2 adds the re-anchor's fields and the integer min_wants edit."""
    if m.schema == 1:
        for i, e in enumerate(m.edits):
            msg = _edit_target(e)
            if not msg and e.from_ == e.to:
                msg = "from and to are the same"
            if not msg and e.line < 0:
                msg = "line must be a positive integer"
            if msg:
                return f"edits[{i}]: {msg}"
        return ""
    reanchor = _is_reanchor(m)
    for i, e in enumerate(m.edits):
        if isinstance(e.from_, int):
            _, slash, last = e.pointer.rpartition("/")
            min_wants = e.has_pointer and slash == "/" and last == "min_wants"
            msg = "" if e.file in (REGISTRY_FILE, LAW_FILE) and min_wants else "an integer edit changes a min_wants"
            msg = msg or _edit_target(e, EDITABLE_FIELDS_2)
            if not msg and e.line != 0:
                msg = "an integer edit has no line"
            if not msg and e.from_ == e.to:
                msg = "from and to are the same"
        else:
            msg = _edit_target(e, EDITABLE_FIELDS_2)
            if not msg and e.file == NETS_FILE and not reanchor:
                msg = "gate/nets.json is edited only in the coordinator's re-anchor map"
            if not msg and e.file == NETS_FILE and "" in (e.from_, e.to) and e.field != "subtest":
                msg = "only subtest is added or dropped by an empty from or to"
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


# Rules 14 to 20, schema 2 only, on the typed map.


def _object_parts(p: str) -> tuple[str, str, list[str], bool]:
    """A Go test object path [<dir>/]<package>.<Name>[.<Member>]: its directory ("." when absent), package, name
    elements, and whether it names a directory."""
    slash = p.rfind("/")
    pkg, _, rest = p[slash + 1 :].partition(".")
    return (p[:slash] if slash >= 0 else "."), pkg, rest.split("."), slash >= 0


def _object_home(p: str) -> str:
    """A test object path's directory and package, <dir>/<package> (the package alone in the root)."""
    directory, pkg, _, has_dir = _object_parts(p)
    return f"{directory}/{pkg}" if has_dir else pkg


def _object_path_problem(p: str) -> str:
    """Rule 14 on one test object path."""
    directory, pkg, names, has_dir = _object_parts(p)
    if has_dir and ("." in directory or not _clean_path(directory)):
        return f"{go_quote(directory)} is not a clean repo-relative path"
    for s in (pkg, *names):
        if not _is_go_identifier(s):
            return f"{go_quote(s)} is not an identifier"
    if len(names) > 2:
        return f"{p} names a member of a member; name the top-level declaration"
    return ""


def _go_moves(m: RenameMap) -> list[tuple[int, Move]]:
    return [(i, mv) for i, mv in enumerate(m.moves) if not is_py_module(mv.from_)]


def _check_object_paths(m: RenameMap) -> str:
    """Rule 14: each Go moves entry's decls and copies, then each merge's keep and drops."""
    for i, mv in _go_moves(m):
        paths = [(f"decls[{j}]", d) for j, d in enumerate(mv.decls)]
        for j, c in enumerate(mv.copies):
            paths += [(f"copies[{j}]: from", c.from_), (f"copies[{j}]: to", c.to)]
        for at, p in paths:
            if msg := _object_path_problem(p):
                return f"moves[{i}]: {at}: {msg}"
    for i, mg in enumerate(m.merges):
        for at, p in [("keep", mg.keep), *((f"drop[{j}]", d) for j, d in enumerate(mg.drop))]:
            if msg := _object_path_problem(p):
                return f"merges[{i}]: {at}: {msg}"
    return ""


def _check_go_moves(m: RenameMap) -> str:
    """Rule 15, entry by entry, its parts in order."""
    moved: set[str] = set()
    for i, mv in _go_moves(m):
        if msg := _go_move_problem(mv, moved):
            return f"moves[{i}]: {msg}"
    return ""


def _go_move_problem(mv: Move, moved: set[str]) -> str:
    for d in (mv.from_, mv.to):
        if d != "." and not _clean_path(d):
            return f"{go_quote(d)} is not a clean repo-relative directory"
    if not mv.decls:
        return "decls must name what the move moves"
    for j, d in enumerate(mv.decls):
        if _object_parts(d)[0] != mv.from_:
            return f"decls[{j}]: {d} is not in {mv.from_}"
    for j, c in enumerate(mv.copies):
        if _object_parts(c.from_)[0] != mv.from_:
            return f"copies[{j}]: from {c.from_} is not in {mv.from_}"
        if _object_parts(c.to)[0] != mv.to:
            return f"copies[{j}]: to {c.to} is not in {mv.to}"
    here: set[str] = set()
    for j, d in enumerate(mv.decls):
        if d in here:
            return f"decls[{j}]: {d} listed twice"
        if d in moved:
            return f"decls[{j}]: {d} is moved twice"
        here.add(d)
    moved |= here
    copies: set[Copy] = set()
    onto: set[str] = set()
    for j, c in enumerate(mv.copies):
        if c.from_ in here:
            return f"copies[{j}]: {c.from_} is both moved and copied"
        if c in copies:
            return f"copies[{j}]: listed twice"
        if c.to in onto:
            return f"copies[{j}]: two objects copy onto {c.to}"
        copies.add(c)
        onto.add(c.to)
    for j, d in enumerate(mv.decls):
        if len(_object_parts(d)[2]) == 2:
            owner = d.rpartition(".")[0]
            if not any(o != d and (o == owner or o.rpartition(".")[0] == owner) for o in mv.decls):
                return f"decls[{j}]: {d} moves a method without its type"
    for k, v in mv.qualifiers:
        if not _is_go_identifier(k):
            return f"qualifiers: {go_quote(k)} is not a package name"
        if v != "" and not _is_go_identifier(v):
            return f"qualifiers: {go_quote(v)} is not a qualifier"
    if mv.from_ == mv.to:
        first = _object_parts(mv.decls[0])[1]
        for j, d in enumerate(mv.decls):
            if _object_parts(d)[1] != first:
                return f"decls[{j}]: a move within {mv.from_} moves one package's declarations"
    if mv.split:
        return "split is Python's"
    return ""


def _check_merges(m: RenameMap) -> str:
    """Rule 15a, merge by merge: each drop in keep's package, keep not dropped, no drop merged twice, no method."""
    merged: set[str] = set()
    for i, mg in enumerate(m.merges):
        home = _object_home(mg.keep)
        for j, d in enumerate(mg.drop):
            if _object_home(d) != home:
                return f"merges[{i}]: drop[{j}]: {d} is not in {home}"
        if mg.keep in mg.drop:
            return f"merges[{i}]: {mg.keep} is both kept and dropped"
        for j, d in enumerate(mg.drop):
            if d in merged:
                return f"merges[{i}]: drop[{j}]: {d} is merged twice"
            merged.add(d)
        for p in (mg.keep, *mg.drop):
            if len(_object_parts(p)[2]) == 2:
                return f"merges[{i}]: {p} is a method; merge its type's callers by hand"
    return ""


def _copy_name(s: str, module: str) -> str:
    """The <name> of <module>:<name>, "" when s is not that form with a Python identifier."""
    name = s.removeprefix(module + ":")
    return name if name != s and _is_py_identifier(name) else ""


def _check_py_moves(m: RenameMap) -> str:
    """Rule 16, entry by entry, its parts in order."""
    for i, mv in enumerate(m.moves):
        if is_py_module(mv.from_) and (msg := _py_move_problem(mv)):
            return f"moves[{i}]: {msg}"
    return ""


def _py_move_problem(mv: Move) -> str:
    if mv.from_ == mv.to:
        return "from and to are the same module"
    if not mv.decls and not mv.copies:
        return "decls and copies are both empty"
    seen: set[str] = set()
    for j, d in enumerate(mv.decls):
        if not _is_py_identifier(d):
            return f"decls[{j}]: {go_quote(d)} is not an identifier"
        if d in seen:
            return f"decls[{j}]: {d} listed twice"
        seen.add(d)
    copied: list[str] = []
    onto: set[str] = set()
    for j, c in enumerate(mv.copies):
        name = _copy_name(c.from_, mv.from_)
        if not name:
            return f"copies[{j}]: from {go_quote(c.from_)} is not {mv.from_}:<name>"
        if not _copy_name(c.to, mv.to):
            return f"copies[{j}]: to {go_quote(c.to)} is not {mv.to}:<name>"
        if name in seen:
            return f"copies[{j}]: {name} is both moved and copied"
        if c.to in onto:
            return f"copies[{j}]: two objects copy onto {c.to}"
        copied.append(name)
        onto.add(c.to)
    if mv.qualifiers:
        return "qualifiers is Go's"
    split: set[str] = set()
    for k, cls in enumerate(mv.split):
        if cls not in copied:
            return f"split[{k}]: {cls} is not copied"
        if cls in split:
            return f"split[{k}]: {cls} listed twice"
        split.add(cls)
    if is_test_module(mv.to):
        if not mv.decls:
            return "a move into a test module names what it moves"
        if mv.split:
            return "split is a support module's"
        if not is_test_module(mv.from_):
            return "a test move takes tests from a test module"
    return ""


def is_test_function_name(name: str) -> bool:
    """Whether go test reads name as a test, benchmark, fuzz target or example: the prefix followed by the end of the
    name or a rune that is not a lower-case letter (Go's unicode.IsLower: category Ll)."""
    for prefix in ("Test", "Benchmark", "Fuzz", "Example"):
        if name.startswith(prefix):
            rest = name.removeprefix(prefix)
            return rest == "" or unicodedata.category(rest[0]) != "Ll"
    return False


# The module whose packages a go: test id names; the second module's packages lie under its path.
_TEST_ID_MODULE = "github.com/vorsar/cep"
# _TEST_ID_MODULE's import path or a package's under it: each element after the module's is one or more of Go's import
# path runes (ASCII letters, digits and -._~+) and does not end in '.', so is neither . nor .. The Go loader's
# modulePackagePattern is the same pattern.
_MODULE_PACKAGE = re.compile(r"github\.com/vorsar/cep(/[A-Za-z0-9._~+-]*[A-Za-z0-9_~+-])*")


def test_id_problem(tid: str) -> str:
    """Rule 17.1 on one test id. A go: id is go:<import path>.<Name>, the import path _TEST_ID_MODULE's or a package's
    under it and Name an identifier go test runs as a test, other than TestMain; a py: id is
    py:<dotted module>.<Class>.<method>, identifiers only, the method starting test, as unittest's TestCase.id() gives
    it."""
    if tid.startswith("go:"):
        path, dot, name = tid.removeprefix("go:").rpartition(".")
        if not dot or not path or not _is_go_identifier(name) or not is_test_function_name(name) or name == "TestMain":
            return f"{tid} names no test function"
        if not _MODULE_PACKAGE.fullmatch(path):
            return f"{tid} names no package of {_TEST_ID_MODULE}"
        return ""
    if tid.startswith("py:"):
        parts = tid.removeprefix("py:").split(".")
        if len(parts) < 3 or not all(_is_py_identifier(x) for x in parts) or not parts[-1].startswith("test"):
            return f"{tid} names no test method"
        return ""
    return "id must start go: or py:"


def _plants_problem(plants: tuple[str, ...] | None) -> str:
    """Rules 17.3 and 18.3 on a proof's plants."""
    if not plants or any(not _clean_path(p) or not p.endswith(".json") for p in plants):
        return "plants must be a non-empty array of plant files"
    seen: set[str] = set()
    for p in plants:
        if not p.startswith(PLANTS_DIR):
            return f"plant {go_quote(p)} is not under {PLANTS_DIR}"
        if p in seen:
            return f"plant {go_quote(p)} listed twice"
        seen.add(p)
    return ""


def _exceptions_problem(proof: Proof) -> str:
    """Rules 17.3 and 18.3 on a proof's exceptions, when present: a non-empty array of objects with exactly unit, a
    string, and reason, a non-empty string."""
    if "exceptions" not in proof.keys:
        return ""
    v = proof.exceptions_json
    if not isinstance(v, list) or not v or not all(isinstance(x, JSONObject) for x in v):
        return "exceptions must be a non-empty array of objects"
    for k, x in enumerate(typing.cast(list[JSONObject], v)):
        if msg := _check_entry_keys(x, ("unit", "reason"), (), _exception_value_type):
            return f"exceptions[{k}]: {msg}"
    return ""


def _exception_value_type(k: str, v: object) -> str:
    if k == "reason":
        return "" if isinstance(v, str) and v != "" else "reason must be a non-empty string"
    if not isinstance(v, str):
        return f"{k} must be a string"
    # unit is <file>:<line>: a clean repo-relative path, then a line number of at least 1 without leading zeros.
    file, colon, line = v.rpartition(":")
    return "" if colon and _clean_path(file) and _declaration_ordinal(line) > 0 else "unit must be <file>:<line>"


def _check_removed(m: RenameMap) -> str:
    """Rule 17, entry by entry."""
    seen: set[str] = set()
    for i, r in enumerate(m.removed):
        if msg := _removal_problem(r, seen):
            return f"removed[{i}]: {msg}"
        seen.add(r.id)
    return ""


def _removal_problem(r: Removal, seen: set[str]) -> str:
    if msg := test_id_problem(r.id):
        return msg
    if r.what not in ("test", "inherited-run"):
        return "what must be test or inherited-run"
    if r.what == "inherited-run" and not r.id.startswith("py:"):
        return "an inherited run is Python's"
    keys = set(r.proof.keys)
    if keys not in ({"plants"}, {"plants", "exceptions"}, {"covered"}):
        return "proof names plants or covered"
    if keys == {"covered"}:
        if r.proof.covered != "unchanged":
            return 'covered must be "unchanged"'
    elif msg := _exceptions_problem(r.proof) or _plants_problem(r.proof.plants):
        return msg
    if r.id in seen:
        return f"{r.id} listed twice"
    return ""


def _go_is_space(c: str) -> bool:
    """Go's unicode.IsSpace."""
    return c in "\t\n\v\f\r \x85\xa0" or (c > "\xff" and unicodedata.category(c) in ("Zs", "Zl", "Zp"))


def _check_changed(m: RenameMap) -> str:
    """Rule 18, entry by entry."""
    ids = {c.id for c in m.changed}
    removed = {r.id for r in m.removed}
    seen: set[str] = set()
    for i, c in enumerate(m.changed):
        if msg := _change_problem(c, seen, ids, removed):
            return f"changed[{i}]: {msg}"
        seen.add(c.id)
    return ""


def _change_problem(c: Change, seen: set[str], ids: set[str], removed: set[str]) -> str:
    if msg := test_id_problem(c.id):
        return msg
    for k, t in enumerate(c.into):
        if msg := test_id_problem(t):
            return f"into[{k}]: {msg}"
    if c.finding == "" or any(_go_is_space(ch) for ch in c.finding):
        return "finding must name one finding id"
    if set(c.proof.keys) not in ({"plants"}, {"plants", "exceptions"}):
        return "proof names plants"
    if msg := _exceptions_problem(c.proof) or _plants_problem(c.proof.plants):
        return msg
    if c.id in seen:
        return f"{c.id} listed twice"
    if c.id in removed:
        return f"{c.id} is also removed"
    into: set[str] = set()
    for k, t in enumerate(c.into):
        if t in into:
            return f"into[{k}]: {t} listed twice"
        if t != c.id and t not in ids:
            return f"into[{k}]: {t} is not a changed entry of this map"
        into.add(t)
    if c.into == (c.id,):
        return f"into names only {c.id}; a body change without successors has no into"
    return ""


def _groups(m: RenameMap) -> list[str]:
    """The non-empty groups of rule 19's table but the re-anchor, in the table's order."""
    split = [bool(mv.split) for mv in m.moves]
    renames = bool(m.go or m.py or m.files or m.packages or m.reshapes)
    others = bool(m.moves or m.merges or m.removed or m.changed)
    named = {
        "rename": renames or (bool(m.literals) and not others),
        "move": not all(split),
        "split": any(split),
        "merge": bool(m.merges),
        "removal": bool(m.removed) and not (split and all(split)),
        "body change": bool(m.changed),
    }
    return [group for group, present in named.items() if present]


def _check_one_kind(m: RenameMap) -> str:
    """Rule 19: a re-anchor holds nets edits only; a split's removals are inherited runs; one group per map."""
    if m.edits and all(e.file == NETS_FILE for e in m.edits):
        if m.go or m.py or m.files or m.packages or m.reshapes or m.literals or m.kept or m.scan or m.text or m.checked:
            return "a re-anchor map holds gate/nets.json edits only"
        if m.moves or m.merges or m.removed or m.changed:
            return "a re-anchor map holds gate/nets.json edits only"
        return ""
    split = [bool(mv.split) for mv in m.moves]
    if m.moves and m.removed and not all(split):
        return "a move and a removal in one map; split the commit"
    if m.moves and all(split):
        for i, r in enumerate(m.removed):
            if r.what != "inherited-run":
                return f"removed[{i}]: a split removes inherited runs only"
    groups = _groups(m)
    if len(groups) > 1:
        return f"a {groups[0]} and a {groups[1]} in one map; split the commit"
    return ""


def _check_literal_tests(m: RenameMap) -> str:
    """Rule 20: each literal's tests named by test ids, none twice."""
    for i, lit in enumerate(m.literals):
        seen: set[str] = set()
        for k, t in enumerate(lit.test):
            if msg := test_id_problem(t):
                return f"literals[{i}]: test[{k}]: {msg}"
            if t in seen:
                return f"literals[{i}]: test[{k}]: {t} listed twice"
            seen.add(t)
    return ""


def _check_reshapes(m: RenameMap) -> str:
    """Rule 21, entry by entry: a clean directory; from and to non-empty arrays of _test.go base names go reads;
    no (dir, name) twice across the entries' from lists, nor across their to lists."""
    froms: set[tuple[str, str]] = set()
    tos: set[tuple[str, str]] = set()
    for i, r in enumerate(m.reshapes):
        if msg := _reshape_problem(r, froms, tos):
            return f"reshapes[{i}]: {msg}"
    return ""


def _reshape_problem(r: Reshape, froms: set[tuple[str, str]], tos: set[tuple[str, str]]) -> str:
    if r.dir != "." and not _clean_path(r.dir):
        return f"{go_quote(r.dir)} is not a clean repo-relative directory"
    if not r.from_ or not r.to:
        return "from and to must be non-empty arrays of file names"
    for f in (*r.from_, *r.to):
        if f.endswith(".py"):
            return "reshapes is Go's; a Python module split is a test move"
        if not f.endswith("_test.go") or "/" in f:
            return f"{go_quote(f)} is not a test file name"
        if f.startswith(("_", ".")):
            return f"{go_quote(f)} is a file go ignores"
    for names, seen in ((r.from_, froms), (r.to, tos)):
        for f in names:
            if (r.dir, f) in seen:
                return f"{f if r.dir == '.' else f'{r.dir}/{f}'} listed twice"
            seen.add((r.dir, f))
    return ""
