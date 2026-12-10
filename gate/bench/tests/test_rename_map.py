"""The rename map's schema 2 in the Python loader: the map directories and the schema each decides, the committed
schema-2 maps, the group a map belongs to, the Python and Go forms of a moves entry, and the schema-2 rules' messages,
each written from the design note's text (§1.1 to §1.3) before the loader held them. The shared fixtures under
tools/astequal/testdata/renamemap/ run through test_renamecheck.py's LoadMapTest."""

import dataclasses
import json
import tempfile
import unittest
from pathlib import Path

from gate.bench import rename_map
from gate.bench.rename_map import MapError

REPO = Path(__file__).parents[3]
V2_MAPS = "docs/sprints/s1-1c-13-renames/"
V1_MAPS = "docs/sprints/s1-1c-12-renames/"
CEP = "github.com/vorsar/cep"

GO_RENAME = {"pkg": CEP + "/internal/runtime", "object": "drain", "to": "flush"}
PY_RENAME = {"module": "gate.runner.tests.test_x", "object": "wrapper", "to": "files_wrapper"}
GO_MOVE = {
    "from": ".",
    "to": "conformance/scenario",
    "decls": ["cep_test.TestTwoInPredicatesAgreeUnderUpserts", "cep_test.fcSnapshotSrc", "cep_test.fcAB"],
    "qualifiers": {},
    "copies": [
        {"from": "cep_test.fcNew", "to": "conformance/scenario/scenario_test.fcNew"},
        {"from": "cep_test.fcFuncSink", "to": "conformance/scenario/scenario_test.fcFuncSink"},
        {"from": "cep_test.fcFuncSink.Write", "to": "conformance/scenario/scenario_test.fcFuncSink.Write"},
    ],
}
PY_COPY = {
    "from": "gate.runner.tests.test_rows_go",
    "to": "gate.runner.tests.support_rows",
    "decls": [],
    "copies": [{"from": "gate.runner.tests.test_rows_go:wrapper", "to": "gate.runner.tests.support_rows:wrapper"}],
}
SPLIT_MOVE = {
    "from": "gate.runner.tests.test_vulns_row",
    "to": "gate.runner.tests.support_vulns",
    "decls": [],
    "copies": [{"from": "gate.runner.tests.test_vulns_row:Scan", "to": "gate.runner.tests.support_vulns:Scan"}],
    "split": ["Scan"],
}
PLANT = "docs/sprints/s1-1c-13-plants/G5-7.json"
INHERITED = {
    "id": "py:gate.runner.tests.test_vulns_row.Exempt.test_a_scan",
    "what": "inherited-run",
    "proof": {"plants": ["docs/sprints/s1-1c-13-plants/S4-4.json"]},
}
MERGE = {"keep": "internal/plan/plan_test.strV", "drop": ["internal/plan/plan_test.strValue"]}
REMOVED = {"id": f"go:{CEP}/internal/validate.TestValidCorpus", "what": "test", "proof": {"covered": "unchanged"}}
NULLS = f"go:{CEP}/internal/expr.TestCompareNulls"
ORDERING = f"go:{CEP}/internal/expr.TestCompareNullsOrdering"
CHANGED = [
    {"id": NULLS, "finding": "G8-41", "into": [NULLS, ORDERING], "proof": {"plants": [PLANT]}},
    {"id": ORDERING, "finding": "G8-41", "proof": {"plants": [PLANT]}},
]
NETS_EDIT = {"file": "gate/nets.json", "net": "G2-98", "field": "pkg", "from": ".", "to": "conformance/scenario"}
FLOOR_EDITS = [
    {"file": "gate/registry.json", "pointer": "/rows/31/min_wants", "from": 86, "to": 85},
    {"file": "gate/law.json", "pointer": "/instruments/40/min_wants", "from": 86, "to": 85},
]
LITERAL = {"file": "gate/timing.json", "from": "internal/playback", "to": "internal/runtime", "line": 3}
DRAIN = f"go:{CEP}/internal/runtime.TestDrainBarrier"
RESHAPE = {"dir": "internal/event", "from": ["s3_2b_2_test.go"], "to": ["decode_test.go", "object_test.go"]}
TEST_MOVE = {"from": "gate.runner.tests.test_gomods", "to": "gate.runner.tests.test_deps", "decls": ["BuiltMark"]}
EXCEPTION = {"unit": "internal/expr/compare_test.go:41", "reason": "no repository mutation reaches it"}


def _bytes(schema: int = 2, **lists: object) -> bytes:
    return json.dumps({"schema": schema, "commit": "test(x): one change"} | lists).encode("utf-8")


def _load(name: str, data: bytes) -> rename_map.RenameMap:
    return rename_map.load_map(name, data)


def _map_dir_problems(directory: Path) -> list[str]:
    """Each *.json in directory that is misnamed under its map directory or refused, in name order."""
    row = next(r for r in rename_map.MAP_DIRS if directory.as_posix().endswith("/" + r.dir.rstrip("/")))
    problems = []
    for path in sorted(directory.glob("*.json")):
        if not row.name.fullmatch(path.name):
            problems.append(f"{path.name}: not <lane>-<n>.json")
        try:
            loaded = _load(str(path), path.read_bytes())
        except MapError as err:
            problems.append(str(err))
            continue
        if loaded.schema != row.schema:
            problems.append(f"{path.name}: schema {loaded.schema}")
    return problems


class MapDirectoryTest(unittest.TestCase):
    def test_committed_v2_maps_load(self) -> None:
        committed = REPO / V2_MAPS
        self.assertEqual(_map_dir_problems(committed) if committed.is_dir() else [], [])
        with tempfile.TemporaryDirectory() as tmp:
            directory = Path(tmp) / V2_MAPS
            directory.mkdir(parents=True)
            if committed.is_dir():
                for path in sorted(committed.glob("*.json")):
                    (directory / path.name).write_bytes(path.read_bytes())
            (directory / "TP-1.json").write_bytes(_bytes(moves=[GO_MOVE]))
            (directory / "G7-1.json").write_bytes(_bytes(moves=[GO_MOVE]))
            self.assertEqual(_map_dir_problems(directory), ["G7-1.json: not <lane>-<n>.json"])

    def test_the_map_directory_decides_the_schema(self) -> None:
        v1 = _bytes(1, go=[GO_RENAME])
        v2 = _bytes(2, go=[GO_RENAME])
        with tempfile.TemporaryDirectory() as tmp:
            for directory, wrong, right, schema in ((V2_MAPS, v1, v2, 2), (V1_MAPS, v2, v1, 1)):
                for name in (f"{tmp}/{directory}TG-1.json", f"{directory}TG-1.json"):
                    with self.subTest(name=name):
                        with self.assertRaises(MapError) as caught:
                            _load(name, wrong)
                        self.assertEqual(
                            str(caught.exception), f"map {name}: a map under {directory} is schema {schema}"
                        )
                        self.assertEqual(_load(name, right).schema, schema)
            # A path in neither directory, or misnamed in one, may carry either schema.
            for name in (f"{tmp}/TG-1.json", f"{V2_MAPS}notes.json", f"{tmp}/x{V2_MAPS}TG-1.json"):
                with self.subTest(name=name):
                    self.assertEqual(_load(name, v1).schema, 1)
                    self.assertEqual(_load(name, v2).schema, 2)

    def test_the_map_directories_and_patterns(self) -> None:
        rows = [(r.dir, r.name.pattern, r.schema) for r in rename_map.MAP_DIRS]
        self.assertEqual(
            rows,
            [
                (V1_MAPS, r"(TG|TP|L[1-6]|X)-[1-9][0-9]*\.json", 1),
                (V2_MAPS, r"(TG|TP|TR|TS|G[1-6]|W2s|S4|P[1-5]|W3s|X)-[1-9][0-9]*\.json", 2),
            ],
        )


class GroupTest(unittest.TestCase):
    def test_each_group_is_named(self) -> None:
        cases = [
            (_bytes(1, go=[GO_RENAME]), "rename"),
            (_bytes(go=[GO_RENAME]), "rename"),
            (_bytes(literals=[LITERAL]), "rename"),
            (_bytes(moves=[GO_MOVE]), "move"),
            (_bytes(moves=[PY_COPY]), "move"),
            (_bytes(moves=[{**PY_COPY, "decls": ["wrapper"], "copies": []}]), "move"),
            (_bytes(moves=[SPLIT_MOVE], removed=[INHERITED]), "split"),
            (_bytes(merges=[MERGE]), "merge"),
            (_bytes(removed=[REMOVED]), "removal"),
            (_bytes(removed=[REMOVED], edits=FLOOR_EDITS), "removal"),
            (_bytes(changed=CHANGED), "body change"),
            (_bytes(changed=CHANGED, edits=FLOOR_EDITS), "body change"),
            (_bytes(edits=[NETS_EDIT]), "re-anchor"),
            (
                _bytes(files=[{"from": "gate/a/tests/test_x.py", "to": "gate/b/tests/test_x.py"}], edits=FLOOR_EDITS),
                "rename",
            ),
            (_bytes(reshapes=[RESHAPE]), "rename"),
            (_bytes(reshapes=[RESHAPE], literals=[LITERAL]), "rename"),
            (_bytes(moves=[TEST_MOVE]), "move"),
            (_bytes(moves=[TEST_MOVE, PY_COPY]), "move"),
        ]
        for data, group in cases:
            with self.subTest(map=data.decode()):
                self.assertEqual(rename_map.map_group(_load("m.json", data)), group)

    def test_a_python_move_and_a_go_move_are_told_apart(self) -> None:
        for s in ("gate.runner.tests.test_x", "a.b", "_a.b_2"):
            with self.subTest(s=s):
                self.assertTrue(rename_map.is_py_module(s))
        for s in (".", "conformance", "conformance/scenario", "gate/proofs", "a.", ".a", "a..b", "gate.x\n", "9a.b"):
            with self.subTest(s=s):
                self.assertFalse(rename_map.is_py_module(s))
        py_move = {"from": "gate.runner.tests.test_x", "to": "gate.runner.tests.support_x", "decls": ["wrapper"]}
        go_move = {"from": ".", "to": "conformance", "decls": ["cep_test.TestX"]}
        one_language = "map m.json: a map renames in one language; split the commit"
        two_kinds = "map m.json: a rename and a move in one map; split the commit"
        for move, same, other in ((py_move, PY_RENAME, GO_RENAME), (go_move, GO_RENAME, PY_RENAME)):
            same_key = "py" if same is PY_RENAME else "go"
            other_key = "go" if same_key == "py" else "py"
            with self.subTest(move=move["from"]):
                self.assertEqual(_refusal(_bytes(moves=[move], **{same_key: [same]})), two_kinds)
                self.assertEqual(_refusal(_bytes(moves=[move], **{other_key: [other]})), one_language)
                self.assertEqual(rename_map.map_group(_load("m.json", _bytes(moves=[move]))), "move")

    def test_a_test_module_is_told_from_a_support_module(self) -> None:
        # Rule 16.7: a test module's last element starts test_; a planted driver's support module is not one.
        for s in (
            "gate.runner.tests.test_deps",
            "test_x.test_y",
            "gate.proofs.drivers.test_api_planted",
        ):
            with self.subTest(s=s):
                self.assertTrue(rename_map.is_test_module(s))
        for s in (
            "gate.runner.tests.support_rows",
            "gate.runner.tests.tests_x",
            "gate.runner.tests.test",
            "gate.proofs.drivers",
            "gate.proofs.drivers.helpers",
            "gate.proofs.drivers.support",
            "gate.proofs.driversx.y",
            "test_x.support",
        ):
            with self.subTest(s=s):
                self.assertFalse(rename_map.is_test_module(s))


class SharedHelpersTest(unittest.TestCase):
    """The loader's matching that the ledger and the test-list comparer read rather than copy."""

    def test_in_pathspecs_reads_git_pathspecs(self) -> None:
        specs = (":(glob)**/test_*.py", "docs/sprints/history.md", ":(glob)docs/reviews/**", ":(glob)a/*/b.py")
        for path, want in (
            ("test_x.py", True),
            ("gate/runner/tests/test_x.py", True),
            ("gate/runner/tests/support_x.py", False),
            ("docs/sprints/history.md", True),
            ("docs/sprints/history.md/x", True),
            ("docs/sprints/history.mdx", False),
            ("docs/reviews/a/b.md", True),
            ("docs/reviews", False),
            ("a/x/b.py", True),
            ("a/x/y/b.py", False),
        ):
            with self.subTest(path=path):
                self.assertEqual(rename_map.in_pathspecs(path, specs), want)
        self.assertFalse(rename_map.in_pathspecs("test_x.py", ()))
        for path in ("docs/sprints/s1-1c-7-record.md", "docs/reviews/x.md", "gate/runner/law.py"):
            with self.subTest(history=path):
                self.assertEqual(rename_map.in_pathspecs(path, rename_map.HISTORY), rename_map.in_history(path))

    def test_test_id_problem_is_rule_17_1(self) -> None:
        for tid in (f"go:{CEP}/internal/runtime.TestX", f"go:{CEP}.TestX", "py:a.B.test_c", "py:a.b.C.test_d"):
            with self.subTest(tid=tid):
                self.assertEqual(rename_map.test_id_problem(tid), "")
        for tid, want in (
            ("go:internal/runtime.TestX", "go:internal/runtime.TestX names no package of github.com/vorsar/cep"),
            (f"go:{CEP}/x.helper", f"go:{CEP}/x.helper names no test function"),
            ("py:a.test_b", "py:a.test_b names no test method"),
            ("TestX", "id must start go: or py:"),
        ):
            with self.subTest(tid=tid):
                self.assertEqual(rename_map.test_id_problem(tid), want)


class ReshapesTestMovesAndExceptionsTest(unittest.TestCase):
    """Reshapes, the Python test move, a proof's exceptions and the empty from or to of a subtest edit, as the loader
    holds them and beside the other keys; rmap_forms_test.go holds the same cases for the Go loader."""

    def test_reshapes_and_exceptions_are_held_as_written(self) -> None:
        m = _load("m.json", _bytes(reshapes=[RESHAPE, {**RESHAPE, "dir": "."}]))
        want = rename_map.Reshape("internal/event", ("s3_2b_2_test.go",), ("decode_test.go", "object_test.go"))
        self.assertEqual(m.reshapes, (want, dataclasses.replace(want, dir=".")))
        proof = {"plants": [PLANT], "exceptions": [EXCEPTION, {**EXCEPTION, "unit": "a_test.go:7"}]}
        held = (
            rename_map.PlantException("internal/expr/compare_test.go:41", "no repository mutation reaches it"),
            rename_map.PlantException("a_test.go:7", "no repository mutation reaches it"),
        )
        changed = _load("m.json", _bytes(changed=[{"id": NULLS, "finding": "G8-41", "proof": proof}]))
        self.assertEqual(changed.changed[0].proof.exceptions, held)
        self.assertEqual(changed.changed[0].proof.plants, (PLANT,))
        removed = _load("m.json", _bytes(removed=[{**REMOVED, "proof": proof}]))
        self.assertEqual(removed.removed[0].proof.exceptions, held)
        self.assertEqual(_load("m.json", _bytes(changed=CHANGED)).changed[0].proof.exceptions, ())

    def test_reshapes_beside_the_other_keys(self) -> None:
        cases = [
            (_bytes(reshapes=[]), "nothing to rename"),
            (_bytes(reshapes=[RESHAPE], py=[PY_RENAME]), "a map renames in one language; split the commit"),
            (_bytes(reshapes=[RESHAPE], go=[GO_RENAME]), "loads"),
            (_bytes(reshapes=[RESHAPE], moves=[GO_MOVE]), "a rename and a move in one map; split the commit"),
            (
                _bytes(reshapes=[RESHAPE], edits=[NETS_EDIT]),
                "edits[0]: gate/nets.json is edited only in the coordinator's re-anchor map",
            ),
            (
                _bytes(reshapes=[{**RESHAPE, "dir": "../x", "from": "x"}]),
                'reshapes[0]: "../x" is not a clean repo-relative directory',
            ),
            (
                _bytes(reshapes=[{**RESHAPE, "from": ["x.py", "y.go"]}]),
                "reshapes[0]: reshapes is Go's; a Python module split is a test move",
            ),
            (_bytes(reshapes=[{**RESHAPE, "from": ["y.go", "x.py"]}]), 'reshapes[0]: "y.go" is not a test file name'),
            (_bytes(reshapes=[{**RESHAPE, "to": [".x_test.go"]}]), 'reshapes[0]: ".x_test.go" is a file go ignores'),
            (_bytes(reshapes=[{**RESHAPE, "to": ["_test.go"]}]), 'reshapes[0]: "_test.go" is a file go ignores'),
            (_bytes(reshapes=[{**RESHAPE, "to": ["s3_2b_2_test.go"]}]), "loads"),
            (
                _bytes(reshapes=[RESHAPE, {**RESHAPE, "from": ["x_test.go"]}]),
                "reshapes[1]: internal/event/decode_test.go listed twice",
            ),
            (
                _bytes(
                    reshapes=[
                        {"dir": "a", "from": ["x_test.go"], "to": ["y_test.go"]},
                        {"dir": "b", "from": ["x_test.go"], "to": ["y_test.go"]},
                    ]
                ),
                "loads",
            ),
            (_bytes(1, reshapes=[RESHAPE], go=[GO_RENAME]), "reshapes needs schema 2"),
        ]
        for data, want in cases:
            with self.subTest(map=data.decode()):
                self.assertEqual(_refusal(data), want if want == "loads" else f"map m.json: {want}")

    def test_test_moves_and_exceptions_beside_the_other_keys(self) -> None:
        nets_test = {**NETS_EDIT, "field": "test", "from": "TestA", "to": "TestB"}
        cases = [
            (_bytes(moves=[TEST_MOVE]), "loads"),
            (_bytes(moves=[{**TEST_MOVE, "to": "gate.proofs.drivers.helpers"}]), "loads"),
            (
                _bytes(moves=[{**TEST_MOVE, "from": "gate.proofs.drivers.helpers"}]),
                "moves[0]: a test move takes tests from a test module",
            ),
            (
                _bytes(moves=[{**TEST_MOVE, "from": "gate.runner.tests.support_deps"}]),
                "moves[0]: a test move takes tests from a test module",
            ),
            (
                _bytes(moves=[{**TEST_MOVE, "decls": ["BuiltMark", "BuiltMark"]}]),
                "moves[0]: decls[1]: BuiltMark listed twice",
            ),
            (_bytes(moves=[{**TEST_MOVE, "qualifiers": {"a": ""}}]), "moves[0]: qualifiers is Go's"),
            (_bytes(edits=[{**nets_test, "field": "subtest", "from": "", "to": "race"}]), "loads"),
            (_bytes(edits=[{**nets_test, "field": "subtest", "from": "race", "to": ""}]), "loads"),
            (
                _bytes(edits=[{**nets_test, "field": "subtest", "from": "", "to": ""}]),
                "edits[0]: from and to are the same",
            ),
            (
                _bytes(edits=[{**nets_test, "from": ""}]),
                "edits[0]: only subtest is added or dropped by an empty from or to",
            ),
            (
                _bytes(edits=[{**nets_test, "field": "py", "to": ""}]),
                "edits[0]: only subtest is added or dropped by an empty from or to",
            ),
            (_bytes(changed=[{**CHANGED[1], "proof": {"exceptions": [EXCEPTION], "plants": [PLANT]}}]), "loads"),
            (_bytes(changed=[{**CHANGED[1], "proof": {"exceptions": [EXCEPTION]}}]), "changed[0]: proof names plants"),
            (
                _bytes(changed=[{**CHANGED[1], "proof": {"plants": [], "exceptions": [{**EXCEPTION, "reason": ""}]}}]),
                "changed[0]: exceptions[0]: reason must be a non-empty string",
            ),
            (
                _bytes(changed=[{**CHANGED[1], "proof": {"plants": [PLANT], "exceptions": [EXCEPTION, "x"]}}]),
                "changed[0]: exceptions must be a non-empty array of objects",
            ),
            (
                _bytes(changed=[{**CHANGED[1], "proof": {"plants": [PLANT], "exceptions": {}}}]),
                "changed[0]: exceptions must be a non-empty array of objects",
            ),
            (
                _bytes(
                    changed=[{**CHANGED[1], "proof": {"plants": [PLANT], "exceptions": [{**EXCEPTION, "reason": 1}]}}]
                ),
                "changed[0]: exceptions[0]: reason must be a non-empty string",
            ),
            (_bytes(removed=[{**REMOVED, "proof": {"plants": [PLANT], "exceptions": [EXCEPTION]}}]), "loads"),
            (
                _bytes(
                    changed=[
                        {
                            **CHANGED[1],
                            "proof": {"plants": [PLANT], "exceptions": [{"unit": "a_test.go:7", "reason": "r"}]},
                        }
                    ]
                ),
                "loads",
            ),
            (
                _bytes(
                    changed=[
                        {
                            **CHANGED[1],
                            "proof": {
                                "plants": [PLANT],
                                "exceptions": [{"unit": "internal/x/a_test.go:120", "reason": "r"}],
                            },
                        }
                    ]
                ),
                "loads",
            ),
            (
                _bytes(
                    changed=[
                        {
                            **CHANGED[1],
                            "proof": {"plants": [PLANT], "exceptions": [{"unit": "a_test.go", "reason": "r"}]},
                        }
                    ]
                ),
                "changed[0]: exceptions[0]: unit must be <file>:<line>",
            ),
            (
                _bytes(
                    changed=[
                        {
                            **CHANGED[1],
                            "proof": {"plants": [PLANT], "exceptions": [{"unit": "a_test.go:0", "reason": "r"}]},
                        }
                    ]
                ),
                "changed[0]: exceptions[0]: unit must be <file>:<line>",
            ),
            (
                _bytes(
                    changed=[
                        {
                            **CHANGED[1],
                            "proof": {"plants": [PLANT], "exceptions": [{"unit": "a_test.go:07", "reason": "r"}]},
                        }
                    ]
                ),
                "changed[0]: exceptions[0]: unit must be <file>:<line>",
            ),
            (
                _bytes(
                    changed=[
                        {
                            **CHANGED[1],
                            "proof": {"plants": [PLANT], "exceptions": [{"unit": "a_test.go:x", "reason": "r"}]},
                        }
                    ]
                ),
                "changed[0]: exceptions[0]: unit must be <file>:<line>",
            ),
            (
                _bytes(
                    changed=[
                        {**CHANGED[1], "proof": {"plants": [PLANT], "exceptions": [{"unit": ":7", "reason": "r"}]}}
                    ]
                ),
                "changed[0]: exceptions[0]: unit must be <file>:<line>",
            ),
            (
                _bytes(
                    changed=[
                        {
                            **CHANGED[1],
                            "proof": {"plants": [PLANT], "exceptions": [{"unit": "../a_test.go:7", "reason": "r"}]},
                        }
                    ]
                ),
                "changed[0]: exceptions[0]: unit must be <file>:<line>",
            ),
            (
                _bytes(
                    changed=[
                        {
                            **CHANGED[1],
                            "proof": {"plants": [PLANT], "exceptions": [{"unit": "a_test.go:7:", "reason": "r"}]},
                        }
                    ]
                ),
                "changed[0]: exceptions[0]: unit must be <file>:<line>",
            ),
            (
                _bytes(removed=[{**REMOVED, "proof": {"plants": [PLANT], "covered": "unchanged"}}]),
                "removed[0]: proof names plants or covered",
            ),
            (
                _bytes(removed=[{**REMOVED, "proof": {"exceptions": [EXCEPTION]}}]),
                "removed[0]: proof names plants or covered",
            ),
        ]
        for data, want in cases:
            with self.subTest(map=data.decode()):
                self.assertEqual(_refusal(data), want if want == "loads" else f"map m.json: {want}")


def _refusal(data: bytes) -> str:
    try:
        _load("m.json", data)
    except MapError as err:
        return str(err)
    return "loads"


class SchemaTwoRulesTest(unittest.TestCase):
    """One map per message of the schema-2 rules, each beside a map that loads."""

    def assertRefused(self, cases: list[tuple[bytes, str]]) -> None:
        for data, want in cases:
            with self.subTest(map=data.decode()):
                self.assertEqual(_refusal(data), want if want == "loads" else f"map m.json: {want}")

    def test_rule_2_schema_and_the_new_keys(self) -> None:
        self.assertRefused(
            [
                (_bytes(3, go=[GO_RENAME]), "schema must be 1 or 2"),
                (_bytes(1, moves=[GO_MOVE]), "moves needs schema 2"),
                (_bytes(1, changed=CHANGED), "changed needs schema 2"),
                (_bytes(1, go=[GO_RENAME]), "loads"),
                (_bytes(2, go=[GO_RENAME]), "loads"),
                (_bytes(moves=[GO_MOVE], why=[]), 'unknown key "why"'),
            ]
        )

    def test_rule_4_value_types(self) -> None:
        self.assertRefused(
            [
                (_bytes(moves={}), "moves must be an array"),
                (_bytes(merges={}), "merges must be an array"),
                (_bytes(removed=["x"]), "removed[0]: not an object"),
                (_bytes(moves=[{**GO_MOVE, "why": 1}]), 'moves[0]: unknown key "why"'),
                (_bytes(moves=[{"from": ".", "to": "x"}]), 'moves[0]: missing "decls"'),
                (_bytes(moves=[{**GO_MOVE, "decls": [1]}]), "moves[0]: decls must be an array of strings"),
                (
                    _bytes(moves=[{**GO_MOVE, "qualifiers": {"cep": 1}}]),
                    "moves[0]: qualifiers must be an object of strings",
                ),
                (
                    _bytes(moves=[{**GO_MOVE, "copies": [{"from": "a", "to": "b", "kind": "x"}]}]),
                    'moves[0]: copies[0]: unknown key "kind"',
                ),
                (_bytes(moves=[{**GO_MOVE, "copies": [{"from": "a"}]}]), 'moves[0]: copies[0]: missing "to"'),
                (
                    _bytes(moves=[{**GO_MOVE, "copies": [{"from": "a", "to": 1}]}]),
                    "moves[0]: copies[0]: to must be a string",
                ),
                (
                    _bytes(moves=[{**SPLIT_MOVE, "split": "Scan"}]),
                    "moves[0]: split must be a non-empty array of strings",
                ),
                (_bytes(merges=[{**MERGE, "drop": []}]), "merges[0]: drop must be a non-empty array of strings"),
                (_bytes(removed=[{**REMOVED, "proof": []}]), "removed[0]: proof must be an object"),
                (_bytes(changed=[{**CHANGED[1], "finding": 41}]), "changed[0]: finding must be a string"),
                (
                    _bytes(changed=[{**CHANGED[0], "into": NULLS}, CHANGED[1]]),
                    "changed[0]: into must be a non-empty array of test ids",
                ),
                (
                    _bytes(changed=[{**CHANGED[0], "into": []}, CHANGED[1]]),
                    "changed[0]: into must be a non-empty array of test ids",
                ),
                (_bytes(changed=[{"id": NULLS, "finding": "G8-41"}]), 'changed[0]: missing "proof"'),
                (
                    _bytes(literals=[{**LITERAL, "test": DRAIN}]),
                    "literals[0]: test must be a non-empty array of test ids",
                ),
                (_bytes(literals=[{**LITERAL, "test": []}]), "literals[0]: test must be a non-empty array of test ids"),
                (_bytes(literals=[{**LITERAL, "test": [DRAIN]}]), "loads"),
                (_bytes(1, go=[GO_RENAME], literals=[{**LITERAL, "test": [DRAIN]}]), 'literals[0]: unknown key "test"'),
                (
                    _bytes(removed=[REMOVED], edits=[{**FLOOR_EDITS[0], "to": "85"}]),
                    "edits[0]: from and to must both be strings or both non-negative integers",
                ),
                (
                    _bytes(removed=[REMOVED], edits=[{**FLOOR_EDITS[0], "to": -1}]),
                    "edits[0]: from and to must both be strings or both non-negative integers",
                ),
                (_bytes(1, go=[GO_RENAME], edits=[FLOOR_EDITS[0]]), "edits[0]: from must be a string"),
            ]
        )

    def test_rules_5_and_6_something_to_prove_in_one_language(self) -> None:
        mixed = {"from": "gate.runner.tests.test_x", "to": "gate/runner", "decls": ["x"]}
        self.assertRefused(
            [
                (_bytes(literals=[LITERAL]), "loads"),
                (_bytes(edits=[NETS_EDIT]), "loads"),
                (_bytes(edits=FLOOR_EDITS), "nothing to rename"),
                (_bytes(kept=[{"file": "a.go", "line": 1, "index": 0, "text": "x"}]), "nothing to rename"),
                (
                    _bytes(moves=[GO_MOVE], removed=[{**INHERITED, "what": "test"}]),
                    "a map renames in one language; split the commit",
                ),
                (_bytes(merges=[MERGE], py=[PY_RENAME]), "a map renames in one language; split the commit"),
                (
                    _bytes(changed=CHANGED, files=[{"from": "gate/a.py", "to": "gate/b.py"}]),
                    "a map renames in one language; split the commit",
                ),
                (
                    _bytes(literals=[{**LITERAL, "test": ["py:a.B.test_c"]}], go=[GO_RENAME]),
                    "a map renames in one language; split the commit",
                ),
                (_bytes(moves=[mixed]), "moves[0]: from and to must both be Go directories or both Python modules"),
            ]
        )

    def test_rules_11_and_12_checked_and_edits(self) -> None:
        self.assertRefused(
            [
                (
                    _bytes(go=[GO_RENAME], checked=["docs/development/testing.md"]),
                    "checked[0]: docs/development/testing.md is live; fix the leftover or keep it",
                ),
                (_bytes(1, go=[GO_RENAME], checked=["docs/development/testing.md"]), "loads"),
                (
                    _bytes(
                        go=[GO_RENAME],
                        checked=[
                            "docs/sprints/s1-1c-7-record.md",
                            "docs/sprints/s1-1c-13-tests.json",
                            "docs/sprints/s1-1c-13-renames/TG-1.json",
                            "docs/sprints/history.md",
                            "docs/sprints/decisions.md",
                            "docs/reviews/x/y.md",
                        ],
                    ),
                    "loads",
                ),
                (
                    _bytes(go=[GO_RENAME], checked=["docs/sprints/sprint-plan.md"]),
                    "checked[0]: docs/sprints/sprint-plan.md is live; fix the leftover or keep it",
                ),
                (_bytes(go=[GO_RENAME], checked=["docs/sprints/s1/x/y.md"]), "loads"),
                (
                    _bytes(removed=[REMOVED], edits=[{**FLOOR_EDITS[0], "pointer": "/rows/0/timeout_s"}]),
                    "edits[0]: an integer edit changes a min_wants",
                ),
                (
                    _bytes(removed=[REMOVED], edits=[{**FLOOR_EDITS[0], "file": "gate/nets.json"}]),
                    "edits[0]: an integer edit changes a min_wants",
                ),
                (
                    _bytes(removed=[REMOVED], edits=[{**FLOOR_EDITS[0], "line": 1}]),
                    "edits[0]: an integer edit has no line",
                ),
                (_bytes(removed=[REMOVED], edits=[{**FLOOR_EDITS[0], "to": 86}]), "edits[0]: from and to are the same"),
                (
                    _bytes(moves=[GO_MOVE], edits=[NETS_EDIT]),
                    "edits[0]: gate/nets.json is edited only in the coordinator's re-anchor map",
                ),
                (_bytes(edits=[{**NETS_EDIT, "field": "test", "from": "TestA", "to": "TestB"}]), "loads"),
                (_bytes(edits=[{**NETS_EDIT, "field": "py", "from": "a.b", "to": "a.c"}]), "loads"),
                (
                    _bytes(edits=[{**NETS_EDIT, "field": "context"}]),
                    "edits[0]: field context is not editable in a rename",
                ),
                (
                    _bytes(1, go=[GO_RENAME], edits=[{**NETS_EDIT, "field": "test"}]),
                    "edits[0]: field test is not editable in a rename",
                ),
            ]
        )

    def test_rule_14_test_object_paths(self) -> None:
        def move(*decls: str) -> bytes:
            return _bytes(moves=[{"from": "internal/plan", "to": "internal/expr", "decls": list(decls)}])

        self.assertRefused(
            [
                (
                    move("internal/plan/plan_test.TestX", "internal/plan/plan_test.T", "internal/plan/plan_test.T.M"),
                    "loads",
                ),
                (
                    _bytes(moves=[{"from": ".", "to": "x", "decls": ["internal//plan/plan_test.TestX"]}]),
                    'moves[0]: decls[0]: "internal//plan" is not a clean repo-relative path',
                ),
                (
                    _bytes(moves=[{"from": ".", "to": "x", "decls": ["a.b/plan_test.TestX"]}]),
                    'moves[0]: decls[0]: "a.b" is not a clean repo-relative path',
                ),
                (
                    _bytes(moves=[{"from": ".", "to": "x", "decls": ["cep_test.9x"]}]),
                    'moves[0]: decls[0]: "9x" is not an identifier',
                ),
                (
                    _bytes(moves=[{"from": ".", "to": "x", "decls": ["_.X"]}]),
                    'moves[0]: decls[0]: "_" is not an identifier',
                ),
                (
                    _bytes(moves=[{"from": ".", "to": "x", "decls": ["cep_test.T.M.x"]}]),
                    "moves[0]: decls[0]: cep_test.T.M.x names a member of a member; name the top-level declaration",
                ),
                (
                    _bytes(
                        moves=[
                            {
                                **GO_MOVE,
                                "copies": [{"from": "cep_test.fcNew", "to": "conformance/scenario/scenario_test.func"}],
                            }
                        ]
                    ),
                    'moves[0]: copies[0]: to: "func" is not an identifier',
                ),
                (
                    _bytes(merges=[{**MERGE, "keep": "internal/plan/plan_test.9"}]),
                    'merges[0]: keep: "9" is not an identifier',
                ),
                (
                    _bytes(merges=[{**MERGE, "drop": [MERGE["drop"][0], "internal/plan/plan_test.a.b.c"]}]),
                    "merges[0]: drop[1]: internal/plan/plan_test.a.b.c names a member of a member; "
                    "name the top-level declaration",
                ),
            ]
        )

    def test_rule_15_go_moves(self) -> None:
        def go(**entry: object) -> bytes:
            return _bytes(moves=[{**GO_MOVE, **entry}])

        fc_ab = "cep_test.fcAB"
        self.assertRefused(
            [
                (go(**{"from": "../x"}), 'moves[0]: "../x" is not a clean repo-relative directory'),
                (go(to="a/./b"), 'moves[0]: "a/./b" is not a clean repo-relative directory'),
                (go(decls=[]), "moves[0]: decls must name what the move moves"),
                (
                    go(decls=["internal/plan/plan_test.TestX"]),
                    "moves[0]: decls[0]: internal/plan/plan_test.TestX is not in .",
                ),
                (
                    go(
                        copies=[
                            {
                                "from": "conformance/scenario/scenario_test.fcNew",
                                "to": "conformance/scenario/scenario_test.fcNew",
                            }
                        ]
                    ),
                    "moves[0]: copies[0]: from conformance/scenario/scenario_test.fcNew is not in .",
                ),
                (
                    go(copies=[{"from": "cep_test.fcNew", "to": "cep_test.fcNew"}]),
                    "moves[0]: copies[0]: to cep_test.fcNew is not in conformance/scenario",
                ),
                (go(decls=[fc_ab, fc_ab]), f"moves[0]: decls[1]: {fc_ab} listed twice"),
                (
                    _bytes(moves=[GO_MOVE, {"from": ".", "to": "internal/x", "decls": [fc_ab]}]),
                    f"moves[1]: decls[0]: {fc_ab} is moved twice",
                ),
                (
                    go(copies=[{"from": fc_ab, "to": "conformance/scenario/scenario_test.fcAB"}]),
                    f"moves[0]: copies[0]: {fc_ab} is both moved and copied",
                ),
                (go(copies=[GO_MOVE["copies"][0], GO_MOVE["copies"][0]]), "moves[0]: copies[1]: listed twice"),
                (
                    go(
                        copies=[
                            GO_MOVE["copies"][0],
                            {"from": "cep_test.fcOther", "to": "conformance/scenario/scenario_test.fcNew"},
                        ]
                    ),
                    "moves[0]: copies[1]: two objects copy onto conformance/scenario/scenario_test.fcNew",
                ),
                (
                    go(decls=["cep_test.fcFuncSink.Write"], copies=[]),
                    "moves[0]: decls[0]: cep_test.fcFuncSink.Write moves a method without its type",
                ),
                (go(decls=["cep_test.fcFuncSink.Write", "cep_test.fcFuncSink.Close"], copies=[]), "loads"),
                (go(qualifiers={"9": ""}), 'moves[0]: qualifiers: "9" is not a package name'),
                (go(qualifiers={"cep": "a.b"}), 'moves[0]: qualifiers: "a.b" is not a qualifier'),
                (go(qualifiers={"cep": "", "runtime": "rt"}), "loads"),
                (
                    _bytes(
                        moves=[
                            {
                                "from": "internal/runtime",
                                "to": "internal/runtime",
                                "decls": ["internal/runtime/runtime.TestA", "internal/runtime/runtime_test.TestB"],
                            }
                        ]
                    ),
                    "moves[0]: decls[1]: a move within internal/runtime moves one package's declarations",
                ),
                (
                    _bytes(
                        moves=[
                            {
                                "from": "internal/runtime",
                                "to": "internal/runtime",
                                "decls": ["internal/runtime/runtime.TestRouterDrops"],
                                "qualifiers": {"runtime": "runtime"},
                            }
                        ]
                    ),
                    "loads",
                ),
                (go(split=["T"]), "moves[0]: split is Python's"),
            ]
        )

    def test_rule_16_python_moves(self) -> None:
        def py(**entry: object) -> bytes:
            return _bytes(moves=[{**PY_COPY, **entry}])

        support = "gate.runner.tests.support_rows"
        self.assertRefused(
            [
                (py(to=PY_COPY["from"]), "moves[0]: from and to are the same module"),
                (py(copies=[]), "moves[0]: decls and copies are both empty"),
                (py(decls=["a.b"], copies=[]), 'moves[0]: decls[0]: "a.b" is not an identifier'),
                (py(decls=["wrapper", "wrapper"], copies=[]), "moves[0]: decls[1]: wrapper listed twice"),
                (
                    py(copies=[{"from": "gate.x.tests.test_y:wrapper", "to": f"{support}:wrapper"}]),
                    'moves[0]: copies[0]: from "gate.x.tests.test_y:wrapper" '
                    "is not gate.runner.tests.test_rows_go:<name>",
                ),
                (
                    py(
                        copies=[
                            {"from": "gate.runner.tests.test_rows_go:wrapper", "to": "gate.x.tests.support_y:wrapper"}
                        ]
                    ),
                    'moves[0]: copies[0]: to "gate.x.tests.support_y:wrapper" '
                    "is not gate.runner.tests.support_rows:<name>",
                ),
                (
                    py(copies=[{"from": "gate.runner.tests.test_rows_go:class", "to": f"{support}:class"}]),
                    'moves[0]: copies[0]: from "gate.runner.tests.test_rows_go:class" '
                    "is not gate.runner.tests.test_rows_go:<name>",
                ),
                (py(decls=["wrapper"]), "moves[0]: copies[0]: wrapper is both moved and copied"),
                (
                    py(
                        copies=[
                            PY_COPY["copies"][0],
                            {"from": "gate.runner.tests.test_rows_go:other", "to": f"{support}:wrapper"},
                        ]
                    ),
                    f"moves[0]: copies[1]: two objects copy onto {support}:wrapper",
                ),
                (py(qualifiers={"a": ""}), "moves[0]: qualifiers is Go's"),
                (py(qualifiers={}), "loads"),
                (_bytes(moves=[{**SPLIT_MOVE, "split": ["Other"]}]), "moves[0]: split[0]: Other is not copied"),
                (_bytes(moves=[{**SPLIT_MOVE, "split": ["Scan", "Scan"]}]), "moves[0]: split[1]: Scan listed twice"),
            ]
        )

    def test_rule_17_test_ids_hold_the_canonical_form(self) -> None:
        """go:<import path>.<Name> with the import path the module's or a package's under it, each element a Go import
        path element, and Name a test function; py:<dotted module>.<Class>.<method>, identifiers only. Anything else is
        refused, naming the id."""
        no_test = " names no test function"
        no_package = f" names no package of {CEP}"
        no_method = " names no test method"
        ids = {
            f"go:{CEP}.TestRoot": "",
            f"go:{CEP}/internal/plan.TestX": "",
            f"go:{CEP}/gate/proofs/drivers.TestX": "",
            f"go:{CEP}/a-b/c_d/e.f/g~h/i+j/.k.TestX": "",
            f"go:{CEP}/internal/plan.TestX y": no_test,
            f"go:{CEP}/internal/plan.TestX(y)": no_test,
            f"go:{CEP}/internal/plan.TestX/y": no_test,
            f"go:{CEP}/internal/plan.TestX-y": no_test,
            f"go:{CEP}/internal/plan.TestX ": no_test,
            "go:internal/plan.TestX": no_package,
            "go:example.com/x.TestX": no_package,
            f"go:{CEP}x/plan.TestX": no_package,
            f"go:{CEP}/.TestX": no_package,
            f"go:{CEP}//plan.TestX": no_package,
            f"go:{CEP}/./plan.TestX": no_package,
            f"go:{CEP}/../plan.TestX": no_package,
            f"go:{CEP}/plan./x.TestX": no_package,
            f"go:{CEP}/my plan.TestX": no_package,
            f"go:{CEP}/internal/plan(x).TestX": no_package,
            f"go: {CEP}/internal/plan.TestX": no_package,
            "py:a.B.test_c": "",
            "py:gate.bench.tests.test_x.T.test_y": "",
            "py:a.test_c": no_method,
            "py:test_c": no_method,
            "py:a.B.test c": no_method,
            "py:a.B.test_c()": no_method,
            "py:a .B.test_c": no_method,
            "py:a.B.test_c ": no_method,
            "py:a..B.test_c": no_method,
        }
        self.assertRefused(
            [
                (_bytes(removed=[{**REMOVED, "id": tid}]), f"removed[0]: {tid}{want}" if want else "loads")
                for tid, want in ids.items()
            ]
        )

    def test_rule_17_removed(self) -> None:
        def removed(**entry: object) -> bytes:
            return _bytes(removed=[{**REMOVED, **entry}])

        self.assertRefused(
            [
                (removed(id="TestX"), "removed[0]: id must start go: or py:"),
                (
                    removed(id=f"go:{CEP}/internal/plan.helper"),
                    f"removed[0]: go:{CEP}/internal/plan.helper names no test function",
                ),
                (
                    removed(id=f"go:{CEP}/internal/plan.TestMain"),
                    f"removed[0]: go:{CEP}/internal/plan.TestMain names no test function",
                ),
                (
                    removed(id=f"go:{CEP}/internal/plan.Testify"),
                    f"removed[0]: go:{CEP}/internal/plan.Testify names no test function",
                ),
                (removed(id=f"go:{CEP}/internal/plan.Test"), "loads"),
                (removed(id=f"go:{CEP}/internal/plan.Test_x"), "loads"),
                (removed(id=f"go:{CEP}/internal/plan.BenchmarkX"), "loads"),
                (removed(id="py:a.B.setUp"), "removed[0]: py:a.B.setUp names no test method"),
                (removed(id="py:a.B.test_c"), "loads"),
                (removed(what="case"), "removed[0]: what must be test or inherited-run"),
                (removed(what="inherited-run"), "removed[0]: an inherited run is Python's"),
                (
                    removed(proof={"plants": [PLANT], "covered": "unchanged"}),
                    "removed[0]: proof names plants or covered",
                ),
                (removed(proof={}), "removed[0]: proof names plants or covered"),
                (removed(proof={"covered": "same"}), 'removed[0]: covered must be "unchanged"'),
                (removed(proof={"plants": []}), "removed[0]: plants must be a non-empty array of plant files"),
                (
                    removed(proof={"plants": ["docs/sprints/s1-1c-13-plants/x.txt"]}),
                    "removed[0]: plants must be a non-empty array of plant files",
                ),
                (
                    removed(proof={"plants": ["docs/sprints/x.json"]}),
                    'removed[0]: plant "docs/sprints/x.json" is not under docs/sprints/s1-1c-13-plants/',
                ),
                (removed(proof={"plants": [PLANT, PLANT]}), f'removed[0]: plant "{PLANT}" listed twice'),
                (removed(proof={"plants": [PLANT]}), "loads"),
                (_bytes(removed=[REMOVED, REMOVED]), f"removed[1]: {REMOVED['id']} listed twice"),
            ]
        )

    def test_rule_18_changed(self) -> None:
        def changed(first: dict, *rest: dict) -> bytes:
            return _bytes(changed=[first, *rest])

        helper = f"go:{CEP}/internal/expr.helper"
        self.assertRefused(
            [
                (changed({**CHANGED[1], "id": "TestX"}), "changed[0]: id must start go: or py:"),
                (
                    changed({**CHANGED[0], "into": [NULLS, helper]}, CHANGED[1]),
                    f"changed[0]: into[1]: {helper} names no test function",
                ),
                (
                    changed({**CHANGED[0], "into": [NULLS, "x"]}, CHANGED[1]),
                    "changed[0]: into[1]: id must start go: or py:",
                ),
                (changed({**CHANGED[1], "finding": "G8 41"}), "changed[0]: finding must name one finding id"),
                (changed({**CHANGED[1], "finding": ""}), "changed[0]: finding must name one finding id"),
                (changed({**CHANGED[1], "proof": {"covered": "unchanged"}}), "changed[0]: proof names plants"),
                (
                    changed({**CHANGED[1], "proof": {"plants": "x.json"}}),
                    "changed[0]: plants must be a non-empty array of plant files",
                ),
                (
                    changed({**CHANGED[1], "proof": {"plants": []}}),
                    "changed[0]: plants must be a non-empty array of plant files",
                ),
                (
                    changed({**CHANGED[1], "proof": {"plants": ["docs/sprints/x.json"]}}),
                    'changed[0]: plant "docs/sprints/x.json" is not under docs/sprints/s1-1c-13-plants/',
                ),
                (
                    changed({**CHANGED[1], "proof": {"plants": [PLANT, PLANT]}}),
                    f'changed[0]: plant "{PLANT}" listed twice',
                ),
                (changed(CHANGED[1], CHANGED[1]), f"changed[1]: {ORDERING} listed twice"),
                (
                    _bytes(changed=[{**CHANGED[1], "id": NULLS}], removed=[{**REMOVED, "id": NULLS}]),
                    f"changed[0]: {NULLS} is also removed",
                ),
                (
                    changed({**CHANGED[0], "into": [NULLS, NULLS]}, CHANGED[1]),
                    f"changed[0]: into[1]: {NULLS} listed twice",
                ),
                (changed({**CHANGED[0]}), f"changed[0]: into[1]: {ORDERING} is not a changed entry of this map"),
                (
                    changed({**CHANGED[0], "into": [NULLS]}),
                    f"changed[0]: into names only {NULLS}; a body change without successors has no into",
                ),
                (changed(*CHANGED), "loads"),
            ]
        )

    def test_rule_19_one_kind(self) -> None:
        plain_py = {"from": "gate.runner.tests.test_a", "to": "gate.runner.tests.support_a", "decls": ["x"]}
        self.assertRefused(
            [
                (_bytes(go=[GO_RENAME], moves=[GO_MOVE]), "a rename and a move in one map; split the commit"),
                (_bytes(moves=[GO_MOVE], changed=CHANGED), "a move and a body change in one map; split the commit"),
                (_bytes(merges=[MERGE], removed=[REMOVED]), "a merge and a removal in one map; split the commit"),
                (_bytes(moves=[GO_MOVE], removed=[REMOVED]), "a move and a removal in one map; split the commit"),
                (
                    _bytes(moves=[SPLIT_MOVE], removed=[{**INHERITED, "what": "test"}]),
                    "removed[0]: a split removes inherited runs only",
                ),
                (
                    _bytes(moves=[SPLIT_MOVE, plain_py], removed=[INHERITED]),
                    "a move and a removal in one map; split the commit",
                ),
                (_bytes(edits=[NETS_EDIT], literals=[LITERAL]), "a re-anchor map holds gate/nets.json edits only"),
                (_bytes(moves=[SPLIT_MOVE], removed=[INHERITED], edits=FLOOR_EDITS), "loads"),
                (_bytes(moves=[GO_MOVE], literals=[LITERAL], edits=FLOOR_EDITS), "loads"),
            ]
        )

    def test_rule_20_literal_tests(self) -> None:
        def literal(*tests: str) -> bytes:
            return _bytes(literals=[{**LITERAL, "test": list(tests)}])

        self.assertRefused(
            [
                (literal("TestX"), "literals[0]: test[0]: id must start go: or py:"),
                (
                    literal(f"go:{CEP}/internal/runtime.helper"),
                    f"literals[0]: test[0]: go:{CEP}/internal/runtime.helper names no test function",
                ),
                (literal("py:a.b.c"), "literals[0]: test[0]: py:a.b.c names no test method"),
                (literal(DRAIN, DRAIN), f"literals[0]: test[1]: {DRAIN} listed twice"),
                (literal(DRAIN, f"go:{CEP}/internal/runtime.TestOther"), "loads"),
            ]
        )

    def test_merges(self) -> None:
        def merge(**entry: object) -> bytes:
            return _bytes(merges=[{**MERGE, **entry}])

        self.assertRefused(
            [
                (
                    merge(drop=["internal/plan/plan.strValue"]),
                    "merges[0]: drop[0]: internal/plan/plan.strValue is not in internal/plan/plan_test",
                ),
                (
                    merge(drop=["internal/plan/plan_test.strV"]),
                    "merges[0]: internal/plan/plan_test.strV is both kept and dropped",
                ),
                (
                    _bytes(merges=[MERGE, {"keep": "internal/plan/plan_test.strW", "drop": MERGE["drop"]}]),
                    "merges[1]: drop[0]: internal/plan/plan_test.strValue is merged twice",
                ),
                (
                    merge(drop=["internal/plan/plan_test.T.M"]),
                    "merges[0]: internal/plan/plan_test.T.M is a method; merge its type's callers by hand",
                ),
            ]
        )

    def test_schema_one_keeps_its_rules(self) -> None:
        self.assertRefused(
            [
                (_bytes(1, edits=[NETS_EDIT]), "nothing to rename"),
                (_bytes(1, literals=[LITERAL]), "nothing to rename"),
                (
                    _bytes(1, go=[GO_RENAME], checked=["gate/x.py"]),
                    "checked[0]: gate/x.py is live; fix the leftover or keep it",
                ),
            ]
        )


class HistoryTest(unittest.TestCase):
    def test_the_history_set_is_the_approved_list(self) -> None:
        self.assertEqual(
            rename_map.HISTORY,
            (
                ":(glob)docs/sprints/s[0-9]*.md",
                ":(glob)docs/sprints/s[0-9]*.json",
                ":(glob)docs/sprints/s[0-9]*/**",
                "docs/sprints/history.md",
                "docs/sprints/decisions.md",
                ":(glob)docs/reviews/**",
            ),
        )


if __name__ == "__main__":
    unittest.main()
