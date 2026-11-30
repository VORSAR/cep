"""The rename map's Python loader (S1.1c-12 design note v4 §1.3) held to the shared fixtures under
tools/astequal/testdata/renamemap/ (§1.4), the same files the Go loader's tests read: the same verdict and the same
message for every fixture."""

import keyword
import re
import tempfile
import unittest
from pathlib import Path

from gate.bench import renamecheck
from gate.bench.renamecheck import (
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
    return renamecheck.load_map(str(path), path.read_bytes())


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
        files=(PathMove("internal/runtime/sync.go", "internal/runtime/stepper.go"),),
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
                    renamecheck.load_map("m.json", data)
                self.assertEqual(str(caught.exception), f"map m.json: {msg}")
        for data in (b"", b"{", b"{} x", b'{"a": NaN}', b'{"a": "\\ud800"}', b"{,}"):
            with self.subTest(data=data):
                with self.assertRaises(MapError) as caught:
                    renamecheck.load_map("m.json", data)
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
    return renamecheck.load_map(
        "test",
        (
            '{"schema":1,"commit":"refactor: names","py":['
            + ",".join(f'{{"module":"{m}","object":"{o}","to":"{t}"}}' for m, o, t in entries)
            + "]}"
        ).encode(),
    )


# One module of every scope shape §3.3 names, written by hand.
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

MODULES = {"gate/canary/sort.py": SHAPES, "gate/bench/mutate.py": "def tail():\n    pass\n"}


def _resolve(*entries: tuple[str, str, str]) -> tuple[list[tuple[int, renamecheck.Binding]], list[str]]:
    index = renamecheck.index_modules(MODULES)
    return renamecheck.resolve_entries(index, _py_map(*entries))


class PyIndexTest(unittest.TestCase):
    """The Python proof's index and the resolution of each py[] entry (design note §1.2's py[].object, §3.3)."""

    def test_module_names(self) -> None:
        self.assertEqual(renamecheck.module_of_path("gate/bench/mutate.py"), "gate.bench.mutate")
        self.assertEqual(renamecheck.module_of_path("gate/bench/__init__.py"), "gate.bench")
        index = renamecheck.index_modules({"pkg/__init__.py": "", "pkg/a.py": "", "notes.txt": "x"})
        self.assertEqual(sorted(index), ["pkg", "pkg.a"])

    def test_module_level_name_resolves(self) -> None:
        got, refused = _resolve(
            ("gate.canary.sort", "LIMIT", "CAP"),
            ("gate.canary.sort", "Box", "Crate"),
            ("gate.canary.sort", "tail", "end"),
        )
        self.assertEqual(refused, [])
        self.assertEqual(
            got,
            [
                (0, renamecheck.Binding("gate.canary.sort", (), "LIMIT")),
                (1, renamecheck.Binding("gate.canary.sort", (), "Box")),
                (2, renamecheck.Binding("gate.canary.sort", (), "tail")),
            ],
        )

    def test_class_member_and_instance_attribute_resolve(self) -> None:
        got, refused = _resolve(
            ("gate.canary.sort", "Box.size", "width"),
            ("gate.canary.sort", "Box.label", "name"),
            ("gate.canary.sort", "Box.put", "store"),
            ("gate.canary.sort", "Box.held", "kept"),
        )
        self.assertEqual(refused, [])
        self.assertEqual(
            [b for _, b in got],
            [renamecheck.Binding("gate.canary.sort", ("Box",), n) for n in ("size", "label", "put", "held")],
        )

    def test_nested_def_resolves(self) -> None:
        got, refused = _resolve(
            ("gate.canary.sort", "outer.inner", "deeper"),
            ("gate.canary.sort", "outer.Local", "Inner"),
            ("gate.canary.sort", "Box.put#what", "item"),
        )
        self.assertEqual(refused, [])
        self.assertEqual(
            [b for _, b in got],
            [
                renamecheck.Binding("gate.canary.sort", ("outer",), "inner"),
                renamecheck.Binding("gate.canary.sort", ("outer",), "Local"),
                renamecheck.Binding("gate.canary.sort", ("Box", "put"), "what", 0),
            ],
        )

    def test_list_comprehension_local_is_the_functions_local_is_equal(self) -> None:
        got, refused = _resolve(("gate.canary.sort", "comp#x", "n"))
        self.assertEqual(refused, [])
        self.assertEqual(got, [(0, renamecheck.Binding("gate.canary.sort", ("comp",), "x", 0))])

    def test_generator_local_by_ordinal_is_equal(self) -> None:
        got, refused = _resolve(("gate.canary.sort", "gen#x@2", "n"), ("gate.canary.sort", "twice#x@2", "m"))
        self.assertEqual(refused, [])
        self.assertEqual(
            [b for _, b in got],
            [
                renamecheck.Binding("gate.canary.sort", ("gen",), "x", 1),
                renamecheck.Binding("gate.canary.sort", ("twice",), "x", 2),
            ],
        )

    def test_ambiguous_generator_and_function_local_is_refused(self) -> None:
        got, refused = _resolve(("gate.canary.sort", "gen#x", "n"))
        self.assertEqual(got, [])
        self.assertEqual(refused, ["py[0]: gen#x names 2 objects; add @1 … @2"])

    def test_lambda_parameter_rename_is_refused(self) -> None:
        got, refused = _resolve(("gate.canary.sort", "lam#x", "n"))
        self.assertEqual(got, [])
        self.assertEqual(
            refused,
            ["py[0]: gate.canary.sort:lam#x is a lambda parameter; lambda parameters are not renamed this sprint"],
        )

    def test_lambda_parameter_by_ordinal_is_refused(self) -> None:
        got, refused = _resolve(
            ("gate.canary.sort", "lam_and_local#x@2", "n"), ("gate.canary.sort", "lam_and_local#x@1", "m")
        )
        self.assertEqual(got, [(1, renamecheck.Binding("gate.canary.sort", ("lam_and_local",), "x", 0))])
        self.assertEqual(
            refused,
            [
                "py[0]: gate.canary.sort:lam_and_local#x@2 is a lambda parameter; lambda parameters are not renamed "
                "this sprint"
            ],
        )

    def test_no_such_object_is_refused(self) -> None:
        got, refused = _resolve(
            ("gate.canary.sort", "Missing", "Found"),
            ("gate.canary.sort", "Box.missing", "found"),
            ("gate.canary.sort", "comp#missing", "found"),
            ("gate.canary.sort", "gen#x@3", "n"),
            ("gate.canary.sort", "outer#inner", "deeper"),
            ("gate.missing", "name", "other"),
        )
        self.assertEqual(got, [])
        self.assertEqual(
            refused,
            [
                "py[0]: gate.canary.sort has no object Missing",
                "py[1]: gate.canary.sort has no object Box.missing",
                "py[2]: gate.canary.sort has no object comp#missing",
                "py[3]: gate.canary.sort has no object gen#x@3",
                "py[4]: gate.canary.sort has no object outer#inner",
                "py[5]: gate.missing has no object name",
            ],
        )

    def test_module_renaming_row_with_after_module_name_is_refused(self) -> None:
        # G5-28's shape: gate/canary/sort.py moves to triage.py; the entry names the after-side module.
        got, refused = _resolve(("gate.canary.triage", "Box", "Crate"))
        self.assertEqual(got, [])
        self.assertEqual(refused, ["py[0]: gate.canary.triage has no object Box"])

    def test_module_renaming_row_uses_before_module_name_is_equal(self) -> None:
        got, refused = _resolve(("gate.canary.sort", "Box", "Crate"))
        self.assertEqual(refused, [])
        self.assertEqual(got, [(0, renamecheck.Binding("gate.canary.sort", (), "Box"))])

    def test_keys_count_new_spellings(self) -> None:
        index = renamecheck.index_modules(MODULES)
        twice_g = renamecheck.Binding("gate.canary.sort", ("twice",), "x", 1)
        twice_h = renamecheck.Binding("gate.canary.sort", ("twice",), "x", 2)
        put_what = renamecheck.Binding("gate.canary.sort", ("Box", "put"), "what", 0)
        box = renamecheck.Binding("gate.canary.sort", (), "Box")
        put = renamecheck.Binding("gate.canary.sort", ("Box",), "put")
        # The after side: no spellings; each generator is its own binding scope of x.
        self.assertEqual(renamecheck.binding_key(index, twice_g, {}), "gate.canary.sort:twice#x@1")
        self.assertEqual(renamecheck.binding_key(index, twice_h, {}), "gate.canary.sort:twice#x@2")
        self.assertEqual(renamecheck.binding_key(index, box, {}), "gate.canary.sort:Box")
        self.assertEqual(renamecheck.binding_key(index, put, {}), "gate.canary.sort:Box.put")
        self.assertEqual(renamecheck.binding_key(index, put_what, {}), "gate.canary.sort:Box.put#what@1")
        # The first generator's x renamed to y: the second is now the first binding scope of x.
        spellings = {twice_g: "y", box: "Crate", put: "store"}
        self.assertEqual(renamecheck.binding_key(index, twice_g, spellings), "gate.canary.sort:twice#y@1")
        self.assertEqual(renamecheck.binding_key(index, twice_h, spellings), "gate.canary.sort:twice#x@1")
        self.assertEqual(renamecheck.binding_key(index, put_what, spellings), "gate.canary.sort:Crate.store#what@1")
        self.assertEqual(renamecheck.binding_key(index, put, spellings), "gate.canary.sort:Crate.store")


if __name__ == "__main__":
    unittest.main()
