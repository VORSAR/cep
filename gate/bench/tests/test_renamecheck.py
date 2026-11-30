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


if __name__ == "__main__":
    unittest.main()
