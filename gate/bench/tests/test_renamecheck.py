"""The rename map's Python loader held to the shared fixtures under tools/astequal/testdata/renamemap/, the same files
the Go loader's tests read: the same verdict and the same message for every fixture."""

import ast
import keyword
import re
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from gate.bench import rename_map, rename_nets, rename_pybodies, rename_pymoves, rename_scopes
from gate.bench.rename_map import (
    GoRename,
    KeptString,
    LawEdit,
    LiteralEdit,
    MapError,
    ObjectPath,
    PathMove,
    RenameMap,
    TextFile,
)

REPO = Path(__file__).parents[3]
FIXTURES = REPO / "tools" / "astequal" / "testdata" / "renamemap"
MAPS = REPO / "docs" / "sprints" / "s1-1c-12-renames"
MAP_NAME = re.compile(r"^(TG|TP|L[1-6]|X)-[1-9][0-9]*\.json$")
CEP = "github.com/vorsar/cep"


def _load(path: Path) -> RenameMap:
    return rename_map.load_map(str(path), path.read_bytes())


def _go_full_want() -> RenameMap:
    """valid/go-full.json, written out by hand from the fixture."""
    return RenameMap(
        schema=1,
        commit="refactor: the production names",
        go=(
            GoRename(CEP + "/internal/text", "IngestFlags", ObjectPath(("IngestFlags",)), "HasInvisibles"),
            GoRename(CEP, "row.what", ObjectPath(("row", "what")), "ownerLabel"),
            GoRename(CEP, "row.put#what", ObjectPath(("row", "put"), has_local=True, local="what"), "setter"),
            GoRename(
                CEP + "/internal/runtime",
                "drain#n@2",
                ObjectPath(("drain",), has_local=True, local="n", ordinal=2, ordinal_text="2"),
                "fired",
            ),
            GoRename(CEP + "/internal/plan", "Anchor", ObjectPath(("Anchor",)), "anchorPoint", unexport=True),
        ),
        files=(PathMove("internal/runtime/pulse.go", "internal/runtime/beat.go"),),
        packages=(PathMove("io", "cepio"),),
        literals=(LiteralEdit("internal/parser/parseerror.go", 196, '"PosElem"', '"PositiveElem"'),),
        edits=(
            LawEdit(
                "gate/nets.json", "w.what", "w.ownerLabel", net="<net id>", field="find", has_net=True, has_field=True
            ),
            LawEdit(
                "gate/nets.json",
                "row.what",
                "row.ownerLabel",
                net="<net id>",
                field="guards",
                has_net=True,
                has_field=True,
            ),
        ),
        kept=(
            KeptString("gate/runner/law.py", line=722, index=1, text='"id"'),
            KeptString("gate/nets.json", index=0, net="<id>", field="replace", context="…start = time.monotonic()…"),
        ),
        scan=("gate/proofs/drivers/test_api_planted.py",),
        text=(
            TextFile("internal/parser/testdata/golden/x.golden", "TestGolden", "-update", "error text names the type"),
        ),
        checked=("docs/sprints/s1-1c-7-record.md",),
    )


def _invalid_want() -> dict[str, str]:
    want: dict[str, str] = {}
    for line in (FIXTURES / "invalid.txt").read_text(encoding="utf-8").splitlines():
        name, sep, msg = line.partition("\t")
        if not sep or not msg:
            raise AssertionError(f"invalid.txt: {line!r} is not <file name><TAB><message>")
        if name in want:
            raise AssertionError(f"invalid.txt: {name} listed twice")
        want[name] = msg
    return want


def _map_dir_problems(directory: Path) -> list[str]:
    """Each *.json in directory that is misnamed or refused, in name order; a missing directory holds no maps."""
    if not directory.is_dir():
        return []
    problems = []
    for path in sorted(directory.glob("*.json")):
        if not MAP_NAME.match(path.name):
            problems.append(f"{path.name}: not <lane>-<n>.json")
        try:
            _load(path)
        except MapError as err:
            problems.append(str(err))
    return problems


class LoadMapTest(unittest.TestCase):
    def test_valid_map_fixtures_load(self) -> None:
        paths = sorted((FIXTURES / "valid").glob("*.json"))
        self.assertGreater(len(paths), 0)
        loaded = {}
        for path in paths:
            with self.subTest(fixture=path.name):
                loaded[path.name] = _load(path)
        self.assertEqual(loaded["go-full.json"], _go_full_want())
        ordinal = RenameMap(
            schema=1,
            commit="refactor(text): IngestFlags -> HasInvisibles",
            go=(
                GoRename(
                    CEP + "/internal/runtime",
                    "F#x@2",
                    ObjectPath(("F",), has_local=True, local="x", ordinal=2, ordinal_text="2"),
                    "y",
                ),
            ),
        )
        self.assertEqual(loaded["local-ordinal.json"], ordinal)
        member = ObjectPath(("encode",), has_local=True, local="field", member=("name",))
        self.assertEqual(loaded["local-type-member.json"].go[0].path, member)

    def test_invalid_map_fixtures_refused(self) -> None:
        want = _invalid_want()
        paths = sorted((FIXTURES / "invalid").glob("*.json"))
        self.assertGreater(len(paths), 0)
        names = {path.name for path in paths}
        self.assertEqual(sorted(names - want.keys()), [], "fixtures with no line in invalid.txt")
        self.assertEqual(sorted(want.keys() - names), [], "invalid.txt lines naming no fixture")
        for path in paths:
            with self.subTest(fixture=path.name):
                full = f"map {path}: {want[path.name]}"
                with self.assertRaises(MapError) as caught:
                    _load(path)
                got = str(caught.exception)
                # not-json.json's message carries the decoder's text; only its prefix is shared by both loaders.
                if path.name == "not-json.json":
                    self.assertTrue(got.startswith(full), f"got {got!r}, want the prefix {full!r}")
                else:
                    self.assertEqual(got, full)

    def test_committed_maps_load(self) -> None:
        self.assertEqual(_map_dir_problems(MAPS), [])
        with tempfile.TemporaryDirectory() as tmp:
            directory = Path(tmp)
            good = (FIXTURES / "valid" / "go-minimal.json").read_bytes()
            (directory / "TG-01.json").write_bytes(good)
            (directory / "X-1.json").write_bytes(good)
            (directory / "L1-2.json").write_bytes(b"[]\n")
            want = [
                f"map {directory / 'L1-2.json'}: the top level is not an object",
                "TG-01.json: not <lane>-<n>.json",
            ]
            self.assertEqual(_map_dir_problems(directory), want)

    def test_decoder_messages(self) -> None:
        # Inputs a fixture file should not hold (broken bytes), built here; each message is rmap.go's decodeMap's.
        # A repeated key is refused where the Go decoder meets it: the outer "a" before the inner object's "b".
        cases = {
            b'{"schema": 1}\xff': "not JSON: invalid UTF-8",
            b"{} {}": "not JSON: more than one top-level value",
            b'{} "x"': "not JSON: more than one top-level value",
            b'{"a": 1, "a": {"b": 1, "b": 2}}': 'duplicate key "a"',
            b'{"go": [{"b": 1, "b": 2}], "go": 1}': 'duplicate key "b"',
            b'{"schema": 1, "commit": "x"} [': "not JSON: more than one top-level value",
        }
        for data, msg in cases.items():
            with self.subTest(data=data):
                with self.assertRaises(MapError) as caught:
                    rename_map.load_map("m.json", data)
                self.assertEqual(str(caught.exception), f"map m.json: {msg}")
        for data in (b"", b"{", b"{} x", b'{"a": NaN}', b'{"a": "\\ud800"}', b"{,}"):
            with self.subTest(data=data):
                with self.assertRaises(MapError) as caught:
                    rename_map.load_map("m.json", data)
                self.assertTrue(str(caught.exception).startswith("map m.json: not JSON: "), str(caught.exception))

    def test_python_keywords_are_the_go_loaders_list(self) -> None:
        # tools/astequal/rmapcheck.go's isPyKeyword lists Python 3.15's keyword.kwlist by hand.
        go_list = [
            "False",
            "None",
            "True",
            "and",
            "as",
            "assert",
            "async",
            "await",
            "break",
            "class",
            "continue",
            "def",
            "del",
            "elif",
            "else",
            "except",
            "finally",
            "for",
            "from",
            "global",
            "if",
            "import",
            "in",
            "is",
            "lambda",
            "nonlocal",
            "not",
            "or",
            "pass",
            "raise",
            "return",
            "try",
            "while",
            "with",
            "yield",
        ]
        self.assertEqual(sorted(keyword.kwlist), sorted(go_list))


def _py_map(*entries: tuple[str, str, str]) -> RenameMap:
    """A map of py[] entries (module, object, to), each object parsed as the loader parses it."""
    return rename_map.load_map(
        "test",
        (
            '{"schema":1,"commit":"refactor: names","py":['
            + ",".join(f'{{"module":"{m}","object":"{o}","to":"{t}"}}' for m, o, t in entries)
            + "]}"
        ).encode(),
    )


# One module of every scope shape the index resolves, written by hand.
SHAPES = """\
import gate.bench.mutate as mutate_alias
from gate.bench import mutate
from gate.bench.mutate import tail
import json

LIMIT = 3


class Box:
    size = 1
    label: str

    def put(self, what):
        self.held = what
        return what


def outer(x):
    def inner():
        return x

    class Local:
        pass

    return inner, Local


def comp(x):
    ys = [x for x in range(3)]
    return ys


def gen(x):
    return list(x for x in range(3))


def twice():
    g = (x for x in range(3))
    h = (x for x in range(4))
    return g, h


def lam():
    return lambda x: x


def lam_and_local(x):
    return lambda x: x + 1


def uses():
    return mutate_alias, mutate, tail, json, LIMIT
"""

MODULES = {"gate/zz/sort.py": SHAPES, "gate/bench/mutate.py": "def tail():\n    pass\n"}


def _resolve(*entries: tuple[str, str, str]) -> tuple[list[tuple[int, rename_scopes.Binding]], list[str]]:
    index = rename_scopes.index_modules(MODULES)
    return rename_scopes.resolve_entries(index, _py_map(*entries))


class PyIndexTest(unittest.TestCase):
    """The Python proof's index and the resolution of each py[] entry's object."""

    def test_module_names(self) -> None:
        self.assertEqual(rename_scopes.module_of_path("gate/bench/mutate.py"), "gate.bench.mutate")
        self.assertEqual(rename_scopes.module_of_path("gate/bench/__init__.py"), "gate.bench")
        index = rename_scopes.index_modules({"pkg/__init__.py": "", "pkg/a.py": "", "notes.txt": "x"})
        self.assertEqual(sorted(index), ["pkg", "pkg.a"])

    def test_module_level_name_resolves(self) -> None:
        got, refused = _resolve(
            ("gate.zz.sort", "LIMIT", "CAP"),
            ("gate.zz.sort", "Box", "Crate"),
            ("gate.zz.sort", "tail", "end"),
        )
        self.assertEqual(refused, [])
        self.assertEqual(
            got,
            [
                (0, rename_scopes.Binding("gate.zz.sort", (), "LIMIT")),
                (1, rename_scopes.Binding("gate.zz.sort", (), "Box")),
                (2, rename_scopes.Binding("gate.zz.sort", (), "tail")),
            ],
        )

    def test_class_member_and_instance_attribute_resolve(self) -> None:
        got, refused = _resolve(
            ("gate.zz.sort", "Box.size", "width"),
            ("gate.zz.sort", "Box.label", "name"),
            ("gate.zz.sort", "Box.put", "store"),
            ("gate.zz.sort", "Box.held", "kept"),
        )
        self.assertEqual(refused, [])
        self.assertEqual(
            [b for _, b in got],
            [rename_scopes.Binding("gate.zz.sort", ("Box",), n) for n in ("size", "label", "put", "held")],
        )

    def test_nested_def_resolves(self) -> None:
        got, refused = _resolve(
            ("gate.zz.sort", "outer.inner", "deeper"),
            ("gate.zz.sort", "outer.Local", "Inner"),
            ("gate.zz.sort", "Box.put#what", "item"),
        )
        self.assertEqual(refused, [])
        self.assertEqual(
            [b for _, b in got],
            [
                rename_scopes.Binding("gate.zz.sort", ("outer",), "inner"),
                rename_scopes.Binding("gate.zz.sort", ("outer",), "Local"),
                rename_scopes.Binding("gate.zz.sort", ("Box", "put"), "what", 0),
            ],
        )

    def test_list_comprehension_local_is_the_functions_local_is_equal(self) -> None:
        got, refused = _resolve(("gate.zz.sort", "comp#x", "n"))
        self.assertEqual(refused, [])
        self.assertEqual(got, [(0, rename_scopes.Binding("gate.zz.sort", ("comp",), "x", 0))])

    def test_generator_local_by_ordinal_is_equal(self) -> None:
        got, refused = _resolve(("gate.zz.sort", "gen#x@2", "n"), ("gate.zz.sort", "twice#x@2", "m"))
        self.assertEqual(refused, [])
        self.assertEqual(
            [b for _, b in got],
            [
                rename_scopes.Binding("gate.zz.sort", ("gen",), "x", 1),
                rename_scopes.Binding("gate.zz.sort", ("twice",), "x", 2),
            ],
        )

    def test_ambiguous_generator_and_function_local_is_refused(self) -> None:
        got, refused = _resolve(("gate.zz.sort", "gen#x", "n"))
        self.assertEqual(got, [])
        self.assertEqual(refused, ["py[0]: gen#x names 2 objects; add @1 … @2"])

    def test_lambda_parameter_rename_is_refused(self) -> None:
        got, refused = _resolve(("gate.zz.sort", "lam#x", "n"))
        self.assertEqual(got, [])
        self.assertEqual(
            refused,
            ["py[0]: gate.zz.sort:lam#x is a lambda parameter; lambda parameters are not renamed this sprint"],
        )

    def test_lambda_parameter_by_ordinal_is_refused(self) -> None:
        got, refused = _resolve(("gate.zz.sort", "lam_and_local#x@2", "n"), ("gate.zz.sort", "lam_and_local#x@1", "m"))
        self.assertEqual(got, [(1, rename_scopes.Binding("gate.zz.sort", ("lam_and_local",), "x", 0))])
        self.assertEqual(
            refused,
            [
                "py[0]: gate.zz.sort:lam_and_local#x@2 is a lambda parameter; lambda parameters are not renamed "
                "this sprint"
            ],
        )

    def test_no_such_object_is_refused(self) -> None:
        got, refused = _resolve(
            ("gate.zz.sort", "Missing", "Found"),
            ("gate.zz.sort", "Box.missing", "found"),
            ("gate.zz.sort", "comp#missing", "found"),
            ("gate.zz.sort", "gen#x@3", "n"),
            ("gate.zz.sort", "outer#inner", "deeper"),
            ("gate.missing", "name", "other"),
        )
        self.assertEqual(got, [])
        self.assertEqual(
            refused,
            [
                "py[0]: gate.zz.sort has no object Missing",
                "py[1]: gate.zz.sort has no object Box.missing",
                "py[2]: gate.zz.sort has no object comp#missing",
                "py[3]: gate.zz.sort has no object gen#x@3",
                "py[4]: gate.zz.sort has no object outer#inner",
                "py[5]: gate.missing has no object name",
            ],
        )

    def test_module_renaming_row_with_after_module_name_is_refused(self) -> None:
        # A module rename: gate/zz/sort.py moves to triage.py; the entry names the after-side module.
        got, refused = _resolve(("gate.zz.triage", "Box", "Crate"))
        self.assertEqual(got, [])
        self.assertEqual(refused, ["py[0]: gate.zz.triage has no object Box"])

    def test_module_renaming_row_uses_before_module_name_is_equal(self) -> None:
        got, refused = _resolve(("gate.zz.sort", "Box", "Crate"))
        self.assertEqual(refused, [])
        self.assertEqual(got, [(0, rename_scopes.Binding("gate.zz.sort", (), "Box"))])

    def test_keys_count_new_spellings(self) -> None:
        index = rename_scopes.index_modules(MODULES)
        twice_g = rename_scopes.Binding("gate.zz.sort", ("twice",), "x", 1)
        twice_h = rename_scopes.Binding("gate.zz.sort", ("twice",), "x", 2)
        put_what = rename_scopes.Binding("gate.zz.sort", ("Box", "put"), "what", 0)
        box = rename_scopes.Binding("gate.zz.sort", (), "Box")
        put = rename_scopes.Binding("gate.zz.sort", ("Box",), "put")
        # The after side: no spellings; each generator is its own binding scope of x.
        self.assertEqual(rename_scopes.binding_key(index, twice_g, {}), "gate.zz.sort:twice#x@1")
        self.assertEqual(rename_scopes.binding_key(index, twice_h, {}), "gate.zz.sort:twice#x@2")
        self.assertEqual(rename_scopes.binding_key(index, box, {}), "gate.zz.sort:Box")
        self.assertEqual(rename_scopes.binding_key(index, put, {}), "gate.zz.sort:Box.put")
        self.assertEqual(rename_scopes.binding_key(index, put_what, {}), "gate.zz.sort:Box.put#what@1")
        # The first generator's x renamed to y: the second is now the first binding scope of x.
        spellings = {twice_g: "y", box: "Crate", put: "store"}
        self.assertEqual(rename_scopes.binding_key(index, twice_g, spellings), "gate.zz.sort:twice#y@1")
        self.assertEqual(rename_scopes.binding_key(index, twice_h, spellings), "gate.zz.sort:twice#x@1")
        self.assertEqual(rename_scopes.binding_key(index, put_what, spellings), "gate.zz.sort:Crate.store#what@1")
        self.assertEqual(rename_scopes.binding_key(index, put, spellings), "gate.zz.sort:Crate.store")


REFS_MODULE = "gate.zz.refs"


def _line_of(source: str, text: str) -> int:
    """The 1-based number of the first source line containing text."""
    return next(n for n, line in enumerate(source.splitlines(), 1) if text in line)


def _references_on(source: str, text: str, module: str = REFS_MODULE) -> list[tuple[str, object]]:
    """Each resolved Name or Attribute on the first line containing text, as (its source, its target), in source
    order (a Name before the Attribute that starts with it)."""
    sources = {**MODULES, "gate/zz/refs.py": source} if module == REFS_MODULE else MODULES
    index = rename_scopes.index_modules(sources)
    found = rename_scopes.references(index, module)
    line = _line_of(source, text)
    nodes = sorted((n for n in found if n.lineno == line), key=lambda n: (n.col_offset, n.end_col_offset))
    return [(ast.unparse(n), found[n]) for n in nodes]


def _local(scope: tuple[str, ...], name: str, holder: int = 0) -> rename_scopes.Binding:
    return rename_scopes.Binding(REFS_MODULE, scope, name, holder)


def _member(scope: tuple[str, ...], name: str) -> rename_scopes.Binding:
    return rename_scopes.Binding(REFS_MODULE, scope, name)


MUTATE = rename_scopes.RepoModule("gate.bench.mutate")
MUTATE_TAIL = rename_scopes.Binding("gate.bench.mutate", (), "tail")


class PyReferencesTest(unittest.TestCase):
    """Every name a module refers to, resolved to its binding by symtable's classification, and a module-qualified
    attribute through its import."""

    def test_import_binds_repo_module_and_object(self) -> None:
        got = _references_on(SHAPES, "return mutate_alias, mutate, tail, json, LIMIT", "gate.zz.sort")
        self.assertEqual(
            got,
            [
                ("mutate_alias", MUTATE),
                ("mutate", MUTATE),
                ("tail", MUTATE_TAIL),
                ("json", rename_scopes.Unresolved("json", "external")),
                ("LIMIT", rename_scopes.Binding("gate.zz.sort", (), "LIMIT")),
            ],
        )
        source = "import gate.bench.mutate\n\n\ndef use():\n    return gate\n"
        self.assertEqual(_references_on(source, "return gate"), [("gate", rename_scopes.RepoModule("gate"))])

    def test_module_attribute_resolves_through_import(self) -> None:
        source = (
            "from gate.bench import mutate\n"
            "import gate.bench.mutate as mutate_alias\n"
            "\n"
            "\n"
            "def use():\n"
            "    return mutate.tail, mutate_alias.tail, mutate.missing\n"
        )
        self.assertEqual(
            _references_on(source, "return mutate.tail"),
            [
                ("mutate", MUTATE),
                ("mutate.tail", MUTATE_TAIL),
                ("mutate_alias", MUTATE),
                ("mutate_alias.tail", MUTATE_TAIL),
                ("mutate", MUTATE),
            ],
        )

    def test_free_variable_resolves_to_enclosing_local(self) -> None:
        source = "def outer(x):\n    def inner():\n        return x\n\n    later = lambda: x\n    return inner, later\n"
        x = _local(("outer",), "x")
        self.assertEqual(_references_on(source, "return x"), [("x", x)])
        self.assertEqual(_references_on(source, "later = lambda"), [("later", _local(("outer",), "later")), ("x", x)])
        self.assertEqual(
            _references_on(source, "return inner, later"),
            [("inner", _member(("outer",), "inner")), ("later", _local(("outer",), "later"))],
        )

    def test_global_and_nonlocal_declarations(self) -> None:
        source = (
            "COUNT = 0\n"
            "\n"
            "\n"
            "def bump():\n"
            "    global COUNT\n"
            "    COUNT = COUNT + 1\n"
            "\n"
            "\n"
            "def outer():\n"
            "    n = 0\n"
            "\n"
            "    def inner():\n"
            "        nonlocal n\n"
            "        n = n + 1\n"
            "\n"
            "    return n\n"
        )
        count = _member((), "COUNT")
        n = _local(("outer",), "n")
        self.assertEqual(_references_on(source, "COUNT = COUNT"), [("COUNT", count), ("COUNT", count)])
        self.assertEqual(_references_on(source, "n = n + 1"), [("n", n), ("n", n)])
        self.assertEqual(_references_on(source, "return n"), [("n", n)])

    def test_class_body_does_not_enclose_method(self) -> None:
        source = (
            "size = 1\n\n\nclass Box:\n    size = 2\n\n    def get(self):\n        return size\n\n    width = size\n"
        )
        self.assertEqual(_references_on(source, "return size"), [("size", _member((), "size"))])
        self.assertEqual(
            _references_on(source, "width = size"),
            [("width", _member(("Box",), "width")), ("size", _member(("Box",), "size"))],
        )

    def test_default_and_decorator_resolve_in_enclosing_scope(self) -> None:
        source = (
            "def wrap(f):\n"
            "    return f\n"
            "\n"
            "\n"
            "def outer(limit, Hint, Base):\n"
            "    @wrap\n"
            "    def inner(n: Hint = limit, *, k=limit):\n"
            "        limit = 1\n"
            "        return limit\n"
            "\n"
            "    class Sub(Base):\n"
            "        Base = 1\n"
            "\n"
            "    later = lambda v=limit: v\n"
            "    return inner, Sub, later\n"
        )
        limit = _local(("outer",), "limit")
        self.assertEqual(_references_on(source, "@wrap"), [("wrap", _member((), "wrap"))])
        self.assertEqual(
            _references_on(source, "def inner("),
            [("Hint", _local(("outer",), "Hint")), ("limit", limit), ("limit", limit)],
        )
        self.assertEqual(_references_on(source, "limit = 1"), [("limit", _local(("outer", "inner"), "limit"))])
        self.assertEqual(_references_on(source, "class Sub("), [("Base", _local(("outer",), "Base"))])
        self.assertEqual(_references_on(source, "Base = 1"), [("Base", _member(("outer", "Sub"), "Base"))])
        self.assertEqual(
            _references_on(source, "later = lambda"),
            [("later", _local(("outer",), "later")), ("limit", limit), ("v", _local(("outer",), "v", 1))],
        )

    def test_comprehension_and_generator_references(self) -> None:
        source = "def pick(rows):\n    kept = [row for row in rows if row]\n    return list(row for row in kept)\n"
        row = _local(("pick",), "row")
        self.assertEqual(
            _references_on(source, "kept = ["),
            [
                ("kept", _local(("pick",), "kept")),
                ("row", row),
                ("row", row),
                ("rows", _local(("pick",), "rows")),
                ("row", row),
            ],
        )
        generator_row = _local(("pick",), "row", 1)
        self.assertEqual(
            _references_on(source, "return list("),
            [
                ("list", rename_scopes.Unresolved("list", "builtin")),
                ("row", generator_row),
                ("row", generator_row),
                ("kept", _local(("pick",), "kept")),
            ],
        )

    def test_builtin_and_external_import_unresolved(self) -> None:
        source = (
            "import json\n"
            "from os import path as ospath\n"
            "\n"
            "\n"
            "def use():\n"
            "    return len(json.dumps(ospath)), undefined_name\n"
        )
        self.assertEqual(
            _references_on(source, "return len("),
            [
                ("len", rename_scopes.Unresolved("len", "builtin")),
                ("json", rename_scopes.Unresolved("json", "external")),
                ("ospath", rename_scopes.Unresolved("ospath", "external")),
                ("undefined_name", rename_scopes.Unresolved("undefined_name", "unbound")),
            ],
        )

    def test_type_parameter_scope_is_walked(self) -> None:
        # gate/wait.py's shape (PEP 695): a generic def's table sits under its type-parameter scope.
        source = (
            "def until[T](state: T, cap_s=LIMIT) -> T:\n"
            "    return state, cap_s\n"
            "\n"
            "\n"
            "class Box[K](list[K]):\n"
            "    def get(self) -> K:\n"
            "        return self\n"
            "\n"
            "\n"
            "LIMIT = 1\n"
        )
        parameter = rename_scopes.Unresolved("T", "type parameter")
        self.assertEqual(
            _references_on(source, "def until["), [("T", parameter), ("LIMIT", _member((), "LIMIT")), ("T", parameter)]
        )
        self.assertEqual(
            _references_on(source, "return state, cap_s"),
            [("state", _local(("until",), "state")), ("cap_s", _local(("until",), "cap_s"))],
        )
        box = rename_scopes.Unresolved("K", "type parameter")
        self.assertEqual(
            _references_on(source, "class Box["), [("list", rename_scopes.Unresolved("list", "builtin")), ("K", box)]
        )
        self.assertEqual(_references_on(source, "def get("), [("K", box)])
        self.assertEqual(_references_on(source, "return self"), [("self", _local(("Box", "get"), "self"))])

    def test_local_of_redefined_function_is_refused(self) -> None:
        source = (
            "class Box:\n"
            "    @property\n"
            "    def x(self):\n"
            "        value = 1\n"
            "        return value\n"
            "\n"
            "    @x.setter\n"
            "    def x(self, value):\n"
            "        self.kept = value\n"
            "\n"
            "\n"
            "def once():\n"
            "    pass\n"
            "\n"
            "\n"
            "def once():\n"
            "    total = 1\n"
            "    return total\n"
        )
        index = rename_scopes.index_modules({**MODULES, "gate/zz/refs.py": source})
        rmap = _py_map((REFS_MODULE, "Box.x#value", "v"), (REFS_MODULE, "once#total", "t"))
        got, refused = rename_scopes.resolve_entries(index, rmap)
        self.assertEqual(got, [])
        self.assertEqual(
            refused,
            [
                "py[0]: Box.x is defined 2 times; a local of it cannot be named",
                "py[1]: once is defined 2 times; a local of it cannot be named",
            ],
        )


if __name__ == "__main__":
    unittest.main()


class FreshImportTest(unittest.TestCase):
    """The proof's modules import each other one way (renamecheck imports its rule modules at the
    top; ImportGraphTest pins the layers); each must import first in a fresh interpreter, as a tool or a test loads
    it."""

    def test_each_proof_module_imports_first(self) -> None:
        modules = sorted(p.stem for p in (REPO / "gate" / "bench").glob("rename*.py")) + ["testlist"]
        self.assertGreater(len(modules), 10)
        for name in modules:
            with self.subTest(module=name):
                code = f"import sys; sys.path.insert(0, {str(REPO)!r}); import gate.bench.{name}"
                result = subprocess.run(
                    [sys.executable, "-I", "-B", "-c", code], capture_output=True, text=True, timeout=60, check=False
                )
                self.assertEqual(result.returncode, 0, result.stderr[-600:])


class ImportGraphTest(unittest.TestCase):
    """The gate.bench modules import each other one way. rename_map is the leaf, rename_scopes sits on it alone, no rule
    module imports renamecheck, and the graph has no cycle; renamecheck's script-run `renamecheck as package_copy`
    import is its one allowed self-import."""

    ALLOWED_SELF_IMPORTS = frozenset({("renamecheck", "renamecheck")})

    def bench_imports(self) -> dict[str, set[str]]:
        """Each gate/bench/*.py module's gate imports, top-level and in-function, from its AST: gate.bench modules by
        their stem, other gate modules by their dotted name."""
        graph: dict[str, set[str]] = {}
        for path in sorted((REPO / "gate" / "bench").glob("*.py")):
            imported: set[str] = set()
            for node in ast.walk(ast.parse(path.read_text(encoding="utf-8"))):
                if isinstance(node, ast.ImportFrom) and node.module and node.module.split(".")[0] == "gate":
                    if node.module == "gate.bench":
                        imported.update(alias.name for alias in node.names)
                    elif node.module.startswith("gate.bench."):
                        imported.add(node.module.removeprefix("gate.bench."))
                    else:
                        imported.update(f"{node.module}.{alias.name}" for alias in node.names)
                elif isinstance(node, ast.Import):
                    for alias in node.names:
                        if alias.name.startswith("gate.bench."):
                            imported.add(alias.name.removeprefix("gate.bench."))
                        elif alias.name.split(".")[0] == "gate":
                            imported.add(alias.name)
            graph[path.stem] = {name for name in imported if (path.stem, name) not in self.ALLOWED_SELF_IMPORTS}
        return graph

    def test_the_graph_is_acyclic(self) -> None:
        graph = self.bench_imports()
        self.assertIn("renamecheck", graph)
        cycles: list[list[str]] = []
        finished: set[str] = set()

        def visit(module: str, trail: list[str]) -> None:
            if module in trail:
                cycles.append([*trail[trail.index(module) :], module])
                return
            if module in finished or module not in graph:
                return
            for imported in sorted(graph[module]):
                visit(imported, [*trail, module])
            finished.add(module)

        for module in sorted(graph):
            visit(module, [])
        self.assertEqual(cycles, [])

    def test_rename_map_imports_nothing_from_gate(self) -> None:
        self.assertEqual(self.bench_imports()["rename_map"], set())

    def test_rename_scopes_imports_only_the_map_and_a_bodys_own_names(self) -> None:
        self.assertEqual(self.bench_imports()["rename_scopes"], {"rename_map", "rename_ownnames"})

    def test_rename_repo_imports_only_rename_map_and_rename_scopes(self) -> None:
        self.assertLessEqual(self.bench_imports()["rename_repo"], {"rename_map", "rename_scopes"})

    def test_rename_reach_imports_only_the_map_and_the_reach_rule(self) -> None:
        graph = self.bench_imports()
        self.assertEqual(graph["rename_reach"], {"rename_map", "gate.runner.testreach"})
        self.assertEqual({m for m, names in graph.items() if "gate.runner.testreach" in names}, {"rename_reach"})

    def test_rename_brings_imports_only_the_map_and_the_scopes(self) -> None:
        self.assertEqual(self.bench_imports()["rename_brings"], {"rename_map", "rename_scopes"})

    def test_rename_looks_imports_only_the_scopes_brings_and_reach(self) -> None:
        self.assertEqual(self.bench_imports()["rename_looks"], {"rename_brings", "rename_reach", "rename_scopes"})

    def test_rename_given_imports_only_the_looks_the_scopes_and_reach(self) -> None:
        self.assertEqual(self.bench_imports()["rename_given"], {"rename_looks", "rename_reach", "rename_scopes"})

    def test_rename_ownnames_imports_nothing_from_gate(self) -> None:
        self.assertEqual(self.bench_imports()["rename_ownnames"], set())

    def test_the_schema_2_rule_modules_import_only_the_map_scopes_pairing_brings_and_reach(self) -> None:
        """The moves', removals', body changes', paths' and rows' rule modules read the map, the scopes, the pairing,
        what an import brings and the ground only, so renamecheck can import each of them."""
        graph = self.bench_imports()
        modules = sorted({"rename_pybodies", "rename_paths", "rename_pymoves", "rename_rows"} & graph.keys())
        self.assertGreaterEqual(set(modules), {"rename_pybodies", "rename_paths", "rename_pymoves", "rename_rows"})
        for name in modules:
            with self.subTest(module=name):
                self.assertLessEqual(
                    graph[name],
                    {
                        "rename_map",
                        "rename_scopes",
                        "rename_pairing",
                        "rename_brings",
                        "rename_given",
                        "rename_looks",
                        "rename_reach",
                        "rename_ownnames",
                    },
                )

    def test_no_module_reads_another_modules_private_name(self) -> None:
        """A gate.bench name another gate/bench module reads is public: no module (tests excluded) reads a
        leading-underscore, non-dunder attribute of a module it binds by `from gate.bench import X`."""
        reads: list[str] = []
        for path in sorted((REPO / "gate" / "bench").glob("*.py")):
            tree = ast.parse(path.read_text(encoding="utf-8"))
            bound = {
                alias.asname or alias.name: alias.name
                for node in ast.walk(tree)
                if isinstance(node, ast.ImportFrom) and node.module == "gate.bench"
                for alias in node.names
            }
            for node in ast.walk(tree):
                if not (isinstance(node, ast.Attribute) and isinstance(node.value, ast.Name)):
                    continue
                dunder = node.attr.startswith("__") and node.attr.endswith("__")
                if node.value.id in bound and node.attr.startswith("_") and not dunder:
                    reads.append(f"{path.stem}:{node.lineno} {bound[node.value.id]}.{node.attr}")
        self.assertEqual(reads, [])

    def test_no_rule_module_imports_renamecheck(self) -> None:
        graph = self.bench_imports()
        rule_modules = sorted(name for name in graph if name.startswith("rename_"))
        self.assertGreater(len(rule_modules), 10)
        for name in rule_modules:
            with self.subTest(module=name):
                self.assertNotIn("renamecheck", graph[name])


def _v2(**keys: object) -> RenameMap:
    """A schema-2 map of the given keys, read by the loader."""
    import json

    return rename_map.load_map("test", json.dumps({"schema": 2, "commit": "test: a kind", **keys}).encode())


PY_MOVE = {"from": "gate.zz.test_a", "to": "gate.zz.support_a", "decls": ["helper"]}
GROUP_MAPS = {
    "move": {"moves": [PY_MOVE]},
    "split": {
        "moves": [
            {
                "from": "gate.zz.test_a",
                "to": "gate.zz.support_a",
                "decls": [],
                "copies": [{"from": "gate.zz.test_a:Scan", "to": "gate.zz.support_a:Scan"}],
                "split": ["Scan"],
            }
        ]
    },
    "removal": {"removed": [{"id": "py:gate.zz.test_a.C.test_x", "what": "test", "proof": {"covered": "unchanged"}}]},
    "body change": {
        "changed": [
            {
                "id": "py:gate.zz.test_a.C.test_x",
                "finding": "G8-1",
                "proof": {"plants": ["docs/sprints/s1-1c-13-plants/TR-1.json"]},
            }
        ]
    },
    "re-anchor": {
        "edits": [{"file": "gate/nets.json", "net": "G2-1", "field": "py", "from": "a.B.test_c", "to": "a.B.test_d"}]
    },
}
# The table of the design note's §3.1: the group → (the rule module, the compare it calls).
GROUP_COMPARES = {
    "move": (rename_pymoves, "compare_moves"),
    "split": (rename_pymoves, "compare_split"),
    "removal": (rename_pybodies, "compare_removed"),
    "body change": (rename_pybodies, "compare_changed"),
    "re-anchor": (rename_nets, "compare_reanchor"),
}


class GroupDispatchTest(unittest.TestCase):
    """A schema-2 map's group picks its compare (the design note's §3.1); a schema-1 map and the rename group take
    compare unchanged, and a Go kind is refused."""

    def test_each_group_selects_its_compare(self) -> None:
        from unittest import mock

        from gate.bench import renamecheck

        for group, keys in sorted(GROUP_MAPS.items()):
            with self.subTest(group=group):
                rmap = _v2(**keys)
                self.assertEqual(rename_map.map_group(rmap), group)
                module, function = GROUP_COMPARES[group]
                # every rule module's compare returns (refused, differ, printed, modules, statements, objects); the
                # re-anchor's is rename_nets' (differ, refused)
                result = ([], []) if group == "re-anchor" else ([], [], ["printed"], 3, 7, 1)
                with (
                    mock.patch.object(module, function, create=True, return_value=result) as called,
                    mock.patch.object(renamecheck, "compare") as rename_compare,
                ):
                    verdict = renamecheck.compare_group({}, {}, rmap, frozenset())
                called.assert_called_once()
                rename_compare.assert_not_called()
                self.assertEqual(verdict.group, group)
                self.assertEqual((verdict.refused, verdict.differ), ((), ()))
                code, lines = renamecheck.verdict_lines(verdict)
                self.assertEqual(code, 0)
                counts = "0 modules, 0 statements" if group == "re-anchor" else "3 modules, 7 statements"
                self.assertEqual(lines[-1], f"renamecheck: {counts} equal; {group}: 1 objects")

    def test_a_schema_1_map_and_the_rename_group_take_compare(self) -> None:
        from unittest import mock

        from gate.bench import renamecheck

        rename = {"py": [{"module": "gate.zz.a", "object": "old", "to": "new"}]}
        for schema in (1, 2):
            with self.subTest(schema=schema):
                import json

                rmap = rename_map.load_map("test", json.dumps({"schema": schema, "commit": "c", **rename}).encode())
                verdict = renamecheck.Verdict((), (), (), (), 1, 2, 1)
                with mock.patch.object(renamecheck, "compare", return_value=verdict) as rename_compare:
                    self.assertIs(renamecheck.compare_group({}, {}, rmap, frozenset()), verdict)
                rename_compare.assert_called_once()

    def test_a_go_kind_under_renamecheck_is_refused(self) -> None:
        from gate.bench import renamecheck

        go_kinds = {
            "move": {"moves": [{"from": ".", "to": "conformance/scenario", "decls": ["cep_test.TestX"]}]},
            "merge": {"merges": [{"keep": "internal/plan/plan_test.strV", "drop": ["internal/plan/plan_test.strW"]}]},
            "removal": {
                "removed": [
                    {
                        "id": "go:github.com/vorsar/cep/internal/plan.TestX",
                        "what": "test",
                        "proof": {"covered": "unchanged"},
                    }
                ]
            },
            "body change": {
                "changed": [
                    {
                        "id": "go:github.com/vorsar/cep/internal/plan.TestX",
                        "finding": "G8-1",
                        "proof": {"plants": ["docs/sprints/s1-1c-13-plants/TR-1.json"]},
                    }
                ]
            },
        }
        for group, keys in sorted(go_kinds.items()):
            with self.subTest(group=group):
                rmap = _v2(**keys)
                self.assertEqual(rename_map.map_group(rmap), group)
                verdict = renamecheck.compare_group({}, {}, rmap, frozenset())
                self.assertEqual(verdict.refused, (renamecheck.GO_MAP_REFUSAL,))
                self.assertEqual(renamecheck.verdict_lines(verdict)[0], 2)

    def test_rows_print_after_checked(self) -> None:
        from gate.bench import renamecheck

        verdict = renamecheck.Verdict((), (), (), ("checked: x",), 1, 1, 1, rows=("a -> b: pytests: p -> q",))
        self.assertEqual(
            renamecheck.verdict_lines(verdict)[1][:2],
            ["renamecheck: checked: x", "renamecheck: rows a -> b: pytests: p -> q"],
        )


class MovedModulesTest(unittest.TestCase):
    """The modules whose rows the proof reads (the design note's §3.7): a cross-directory files pair, and each Python
    moves entry into a test module; a support module a copy creates runs in no pytests row by design and is not one."""

    def test_a_copy_into_a_new_support_module_is_not_a_moved_module(self) -> None:
        from gate.bench import renamecheck

        copy = {k: v for k, v in GROUP_MAPS["split"]["moves"][0].items() if k != "split"}
        for kind, entry in (("copy", copy), ("re-point", PY_MOVE), ("split", GROUP_MAPS["split"]["moves"][0])):
            with self.subTest(kind=kind):
                rmap = _v2(moves=[entry])
                self.assertEqual(renamecheck.moved_modules(rmap), [])

    def test_a_move_into_a_test_module_is_a_moved_module(self) -> None:
        from gate.bench import renamecheck

        rmap = _v2(moves=[{"from": "gate.zz.test_a", "to": "gate.zz.test_b", "decls": ["ATest"]}])
        self.assertEqual(renamecheck.moved_modules(rmap), [("gate/zz/test_a.py", "gate/zz/test_b.py")])

    def test_a_files_pair_across_directories_is_a_moved_module(self) -> None:
        from gate.bench import renamecheck

        rmap = _v2(files=[{"from": "gate/zz/test_a.py", "to": "gate/yy/support_a.py"}])
        self.assertEqual(
            renamecheck.moved_modules(rmap),
            [("gate/zz/test_a.py", "gate/yy/support_a.py")],
        )
