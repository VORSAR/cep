"""Rule J and the path forms for the Python proof: case for case the Go reference's tests
(tools/astequal/lawfiles_test.go and others_test.go's path-form tests, same inputs and messages), and the shared fixture
set gate/bench/tests/testdata/renamecheck/others/ that the Go proof reads too."""

import json
import pathlib
import unittest
from collections.abc import Callable

from gate.bench import (
    rename_editscope,
    rename_lawfiles,
    rename_map,
    rename_nets,
    rename_others,
    rename_pairing,
    rename_scopes,
    rename_strings,
    renamecheck,
)
from gate.bench.rename_map import RenameMap

MODULE = "github.com/vorsar/cep"
OTHERS = pathlib.Path(__file__).parent / "testdata" / "renamecheck" / "others"
IMPORT_RULES = "tools/importcheck/rules.json"

REGISTRY_BEFORE = """{"schema": 1, "rows": [{"id": "unit", "timeout_s": 120, "blocking": true, "needs": null,
 "guards": "admStream 0 holds after a drain"}]}"""

REGISTRY_AFTER_EDITED = """{"schema": 1, "rows": [{"id": "unit", "timeout_s": 120, "blocking": true, "needs": null,
 "guards": "admitStream 0 holds after a drain"}]}"""

LAW_GORUN_BEFORE = """{"paths": [{"path": "gate/zz/spawn.py", "kind": "driver", "note": "see gate/zz/spawn.py"},
 {"path": "gate.zz.spawn.main", "kind": "entry"}]}"""

LAW_GORUN_AFTER = """{"paths": [{"path": "gate/zz/proc.py", "kind": "driver", "note": "see gate/zz/spawn.py"},
 {"path": "gate.zz.proc.main", "kind": "entry"}]}"""

GORUN_MOVE = [{"from": "gate/zz/spawn.py", "to": "gate/zz/proc.py"}]


def loaded_map(**lists: object) -> rename_map.RenameMap:
    """A rename map from its lists, through the Python map loader."""
    return rename_map.load_map("test", json.dumps({"schema": 1, "commit": "refactor: test", **lists}).encode())


def adm_stream_map(*edits: dict) -> rename_map.RenameMap:
    """The field admStream renamed to admitStream, with the given edits."""
    go = [{"pkg": "github.com/vorsar/cep/internal/plan", "object": "state.admStream", "to": "admitStream"}]
    return loaded_map(go=go, edits=list(edits))


def registry_edit(pointer: str, from_: str, to: str, line: int = 0) -> dict:
    edit = {"file": "gate/registry.json", "pointer": pointer, "from": from_, "to": to}
    if line:
        edit["line"] = line
    return edit


class RuleJTwinsTest(unittest.TestCase):
    """lawfiles_test.go, one method per Go test function."""

    def check_rule_j(
        self, path: str, before: str, after: str, rmap: rename_map.RenameMap, differ: list[str], refused: list[str]
    ) -> None:
        anchor = rename_lawfiles.PathFormsAnchor(MODULE, frozenset())
        got = rename_lawfiles.compare_rule_j(path, before.encode(), after.encode(), rmap, anchor)
        self.assertEqual(got, (differ, refused))

    def test_renamed_registry_timeout_changed_unequal(self) -> None:
        after = """{"schema": 1, "rows": [{"id": "unit", "timeout_s": 240, "blocking": true, "needs": null,
 "guards": "admitStream 0 holds after a drain"}]}"""
        rmap = adm_stream_map(registry_edit("/rows/0/guards", "admStream", "admitStream"))
        self.check_rule_j(
            "gate/registry.json",
            REGISTRY_BEFORE,
            after,
            rmap,
            ["gate/registry.json: /rows/0/timeout_s: 120 → 240, want 120"],
            [],
        )

    def test_renamed_law_code_changed_unequal(self) -> None:
        before = (
            '{"schema": 1, "paths": [{"path": "gate/nets.json", "kind": "nets"}, {"path": "api/", "kind": "golden"}]}'
        )
        after = (
            '{"schema": 1, "paths": [{"path": "gate/nets.json", "kind": "nets"}, {"path": "api/", "kind": "goldens"}]}'
        )
        self.check_rule_j(
            "gate/law.json",
            before,
            after,
            adm_stream_map(),
            ['gate/law.json: /paths/1/kind: "golden" → "goldens", want "golden"'],
            [],
        )

    def test_renamed_registry_edit_listed_equal(self) -> None:
        rmap = adm_stream_map(registry_edit("/rows/0/guards", "admStream", "admitStream"))
        self.check_rule_j("gate/registry.json", REGISTRY_BEFORE, REGISTRY_AFTER_EDITED, rmap, [], [])
        # The same edit, located by its line within the value.
        before = '{"rows": [{"guards": "drain\\nadmStream 0 holds;\\nadmStream 1 holds"}]}'
        after = '{"rows": [{"guards": "drain\\nadmitStream 0 holds;\\nadmStream 1 holds"}]}'
        by_line = adm_stream_map(registry_edit("/rows/0/guards", "admStream", "admitStream", line=2))
        self.check_rule_j("gate/registry.json", before, after, by_line, [], [])
        # Without its edit the same change differs.
        self.check_rule_j(
            "gate/registry.json",
            REGISTRY_BEFORE,
            REGISTRY_AFTER_EDITED,
            adm_stream_map(),
            [
                'gate/registry.json: /rows/0/guards: "admStream 0 holds after a drain" → '
                '"admitStream 0 holds after a drain", want "admStream 0 holds after a drain"'
            ],
            [],
        )

    def test_renamed_path_form_substituted_equal(self) -> None:
        rmap = loaded_map(files=GORUN_MOVE)
        self.check_rule_j("gate/law.json", LAW_GORUN_BEFORE, LAW_GORUN_AFTER, rmap, [], [])
        # The prose holding the path is not substituted: changing it differs.
        after = """{"paths": [{"path": "gate/zz/proc.py", "kind": "driver", "note": "see gate/zz/proc.py"},
 {"path": "gate.zz.proc.main", "kind": "entry"}]}"""
        self.check_rule_j(
            "gate/law.json",
            LAW_GORUN_BEFORE,
            after,
            rmap,
            [
                'gate/law.json: /paths/0/note: "see gate/zz/spawn.py" → "see gate/zz/proc.py", '
                'want "see gate/zz/spawn.py"'
            ],
            [],
        )

    def test_renamed_edit_path_forms_already_make_refused(self) -> None:
        edit = {"file": "gate/law.json", "pointer": "/paths/1/path", "from": "spawn", "to": "proc"}
        rmap = loaded_map(files=GORUN_MOVE, edits=[edit])
        self.check_rule_j(
            "gate/law.json",
            LAW_GORUN_BEFORE,
            LAW_GORUN_AFTER,
            rmap,
            [],
            ["edits[0]: the path forms already make this change"],
        )

    def test_renamed_edit_not_found_refused(self) -> None:
        rmap = adm_stream_map(
            registry_edit("/rows/0/id", "admStream", "admitStream"),
            registry_edit("/rows/3/guards", "admStream", "admitStream"),
            registry_edit("/rows/0/timeout_s", "admStream", "admitStream"),
            {"file": "gate/law.json", "pointer": "/rows/0/guards", "from": "admStream", "to": "admitStream"},
            registry_edit("/rows/0/guards", "admStream", "admitStream"),
        )
        self.check_rule_j(
            "gate/registry.json",
            REGISTRY_BEFORE,
            REGISTRY_AFTER_EDITED,
            rmap,
            [],
            [
                'edits[0]: "admStream" not found in gate/registry.json /rows/0/id',
                'edits[1]: "admStream" not found in gate/registry.json /rows/3/guards',
                'edits[2]: "admStream" not found in gate/registry.json /rows/0/timeout_s',
            ],
        )

    def test_renamed_edit_not_a_rename_refused(self) -> None:
        after = """{"schema": 1, "rows": [{"id": "unit", "timeout_s": 120, "blocking": true, "needs": null,
 "guards": "admissionFlow 0 holds after a drain"}]}"""
        rmap = adm_stream_map(registry_edit("/rows/0/guards", "admStream", "admissionFlow"))
        self.check_rule_j(
            "gate/registry.json",
            REGISTRY_BEFORE,
            after,
            rmap,
            [],
            [
                'edits[0]: "admStream" → "admissionFlow" is not a rename under this map '
                "(admStream → admissionFlow is not a pair of the map)"
            ],
        )

    def test_renamed_edit_listed_unchanged_refused(self) -> None:
        rmap = adm_stream_map(registry_edit("/rows/0/guards", "admStream", "admitStream"))
        self.check_rule_j(
            "gate/registry.json",
            REGISTRY_BEFORE,
            REGISTRY_BEFORE,
            rmap,
            [],
            ["edits[0]: listed but gate/registry.json /rows/0/guards is unchanged"],
        )

    def test_rule_j_key_order_changed_unequal(self) -> None:
        before = '{"timeouts": {"unit": 1, "race": 2.5}}'
        after = '{"timeouts": {"race": 2.5, "unit": 1}}'
        self.check_rule_j(
            "gate/registry.json",
            before,
            after,
            adm_stream_map(),
            [
                'gate/registry.json: /timeouts: {"unit":1,"race":2.5} → {"race":2.5,"unit":1}, '
                'want {"unit":1,"race":2.5}'
            ],
            [],
        )

    def test_rule_j_duplicate_key_refused(self) -> None:
        self.check_rule_j(
            "gate/law.json",
            '{"paths": [{"path": "a", "path": "b"}]}',
            '{"paths": []}',
            adm_stream_map(),
            [],
            ['gate/law.json: duplicate key "path"'],
        )
        self.check_rule_j(
            "gate/law.json",
            '{"paths": []}',
            '{"paths": [], "paths": []}',
            adm_stream_map(),
            [],
            ['gate/law.json: duplicate key "paths"'],
        )

    def test_rule_j_import_rules_key_substituted(self) -> None:
        rmap = loaded_map(packages=[{"from": "io", "to": "cepio"}])
        before = """{"module": "github.com/vorsar/cep", "allow": {"": ["internal/plan", "io"],
 "io": [], "io/*": ["", "io"], "iox": ["io/fs"]}}"""
        after = """{"module": "github.com/vorsar/cep", "allow": {"": ["internal/plan", "cepio"],
 "cepio": [], "cepio/*": ["", "cepio"], "iox": ["io/fs"]}}"""
        self.check_rule_j(IMPORT_RULES, before, after, rmap, [], [])
        # A key the path forms move, left unmoved, differs at its object.
        unmoved = """{"module": "github.com/vorsar/cep", "allow": {"": ["internal/plan", "cepio"],
 "cepio": [], "io/*": ["", "cepio"], "iox": ["io/fs"]}}"""
        self.check_rule_j(
            IMPORT_RULES,
            before,
            unmoved,
            rmap,
            [
                IMPORT_RULES + ": /allow: "
                '{"":["internal/plan","io"],"io":[],"io/*":["","io"],"iox":["io/fs"]} → '
                '{"":["internal/plan","cepio"],"cepio":[],"io/*":["","cepio"],"iox":["io/fs"]}, '
                'want {"":["internal/plan","cepio"],"cepio":[],"cepio/*":["","cepio"],"iox":["io/fs"]}'
            ],
            [],
        )


class PathFormsTwinsTest(unittest.TestCase):
    """others_test.go's path-form and pair tests."""

    def test_path_forms_packages_pair(self) -> None:
        rmap = loaded_map(packages=[{"from": "io", "to": "connectors"}])
        tracked = frozenset({"io/inmemory/source.go", "io/doc.go"})
        rows = (
            ("gate/law.json", "./io/inmemory", "./connectors/inmemory"),
            ("gate/law.json", "./io", "./connectors"),
            ("gate/registry.json", "github.com/vorsar/cep/io", "github.com/vorsar/cep/connectors"),
            ("gate/registry.json", "github.com/vorsar/cep/io/inmemory", "github.com/vorsar/cep/connectors/inmemory"),
            (IMPORT_RULES, "io/*", "connectors/*"),
            (IMPORT_RULES, "io/...", "connectors/..."),
            (IMPORT_RULES, "io", "connectors"),
            ("gate/registry.json", "io/inmemory", "connectors/inmemory"),
            ("gate/registry.json", "io/inmemory/...", "connectors/inmemory/..."),
            ("gate/registry.json", "io/doc.go", "connectors/doc.go"),
            # Not substituted: bare io outside rules.json, the standard library's io/fs, prose, other prefixes.
            ("gate/registry.json", "io", "io"),
            (IMPORT_RULES, "io/fs", "io/fs"),
            ("gate/law.json", "see io/inmemory for the source", "see io/inmemory for the source"),
            ("gate/law.json", "github.com/vorsar/cep/iox", "github.com/vorsar/cep/iox"),
            ("gate/law.json", "github.com/vorsar/cep/internal/io", "github.com/vorsar/cep/internal/io"),
            ("gate/law.json", "./iox", "./iox"),
        )
        for file, value, want in rows:
            with self.subTest(file=file, value=value):
                self.assertEqual(rename_lawfiles.apply_path_forms(file, value, rmap, MODULE, tracked), want)

    def test_path_forms_files_pair_and_dotted_module(self) -> None:
        # Go's test mixes a .go and .py move in one map, which the map loader refuses; the moves are built directly.
        moves = (
            rename_map.PathMove("gate/zz/spawn.py", "gate/zz/proc.py"),
            rename_map.PathMove("gate/old/__init__.py", "gate/fresh/__init__.py"),
            rename_map.PathMove("internal/plan/row.go", "internal/plan/rows.go"),
        )
        rmap = rename_map.RenameMap(schema=1, commit="refactor: test", files=moves)
        rows = (
            ("gate/zz/spawn.py", "gate/zz/proc.py"),
            ("gate/zz/spawn.py:12", "gate/zz/proc.py:12"),
            ("gate/zz/spawn.py#run", "gate/zz/proc.py#run"),
            ("gate.zz.spawn", "gate.zz.proc"),
            ("gate.zz.spawn.run", "gate.zz.proc.run"),
            ("gate.old", "gate.fresh"),
            ("gate.old.helper", "gate.fresh.helper"),
            ("internal/plan/row.go:40", "internal/plan/rows.go:40"),
            # Not substituted: prose holding the path, a longer name, a Go file's dotted form.
            ("see gate/zz/spawn.py for the driver", "see gate/zz/spawn.py for the driver"),
            ("gate/zz/spawn.pyc", "gate/zz/spawn.pyc"),
            ("gate.zz.spawnner", "gate.zz.spawnner"),
            ("internal.plan.row", "internal.plan.row"),
        )
        for value, want in rows:
            with self.subTest(value=value):
                self.assertEqual(
                    rename_lawfiles.apply_path_forms("gate/law.json", value, rmap, MODULE, frozenset()), want
                )

    def test_rename_pairs_include_module_and_package_elements(self) -> None:
        plan = "github.com/vorsar/cep/internal/plan"
        go = tuple(
            rename_map.GoRename(plan, obj, rename_map.ObjectPath(scope=tuple(obj.split("."))), to)
            for obj, to in (("Row.name", "label"), ("Col.name", "title"), ("Cell.name", "label"))
        )
        files = (
            rename_map.PathMove("gate/zz/spawn.py", "gate/zz/proc.py"),
            rename_map.PathMove("internal/plan/row.go", "internal/plan/rows.go"),
        )
        packages = (rename_map.PathMove("io/inmemory", "cepio/inmemory"),)
        rmap = rename_map.RenameMap(schema=1, commit="refactor: test", go=go, files=files, packages=packages)
        # internal/plan/row.go → rows.go pairs row → rows, as the Go twin (others_test.go) pairs it since 679bcaf3.
        want = {"name": ["label", "title"], "spawn": ["proc"], "row": ["rows"], "io": ["cepio"]}
        self.assertEqual(rename_pairing.rename_pairs(rmap), want)
        py = loaded_map(
            py=[
                {"module": "gate.bench.mutate", "object": "run", "to": "execute"},
                {"module": "gate.bench.compare", "object": "run", "to": "execute"},
            ]
        )
        self.assertEqual(rename_pairing.rename_pairs(py), {"run": ["execute"]})


type Judged = tuple[list[str], list[str], list[str]]


def read_tree(root: pathlib.Path) -> dict[str, str]:
    """Every file under root: slash path → text."""
    return {case_file_name(p, root): p.read_bytes().decode() for p in sorted(root.rglob("*")) if p.is_file()}


def case_file_name(stored: pathlib.Path, root: pathlib.Path) -> str:
    """The path a fixture stands for: a case's x.py is stored as x.py.txt (only test modules may end .py here)."""
    name = stored.relative_to(root).as_posix()
    return name.removesuffix(".txt") if name.endswith(".py.txt") else name


def stored_file_name(path: str) -> str:
    """The name a case's file is stored under: x.py as x.py.txt (case_file_name's inverse)."""
    return path + ".txt" if path.endswith(".py") else path


def read_cases() -> dict:
    return json.loads((OTHERS / "cases.json").read_text(encoding="utf-8"))


class SharedOthersFixturesTest(unittest.TestCase):
    """The shared fixture set: one rule, two implementations, one fixture set."""

    def test_cases_manifest_lists_every_directory(self) -> None:
        cases = read_cases()["cases"]
        listed = [case["dir"] for case in cases]
        self.assertEqual(listed, sorted(set(listed)), "cases.json lists each directory once, sorted")
        on_disk = sorted(entry.name for entry in OTHERS.iterdir() if entry.is_dir())
        self.assertEqual(listed, on_disk)
        for case in cases:
            with self.subTest(case=case["dir"]):
                root = OTHERS / case["dir"]
                self.assertIn(case["rule"], ("J", "T", "N", "other-files", "edit-scope"))
                self.assertIn(case["exit"], (0, 1, 2))
                if case["exit"] or case["rule"] != "other-files":  # at exit 0 other-files lists the files read
                    self.assertEqual(case["exit"] == 0, case["lines"] == [])
                self.assertTrue((root / "before" / stored_file_name(case["file"])).is_file())
                self.assertTrue((root / "after" / stored_file_name(case["file"])).is_file())
                for name in ("map.go.json", "map.py.json") if case["rule"] == "edit-scope" else ("map.json",):
                    rename_map.load_map(case["dir"], (root / name).read_bytes())

    def test_shared_others_fixtures_rule_j(self) -> None:
        manifest = read_cases()
        rule_j = [case for case in manifest["cases"] if case["rule"] == "J"]
        self.assertGreaterEqual(len(rule_j), 7, "the rule-J cases had their chance")
        for case in rule_j:
            with self.subTest(case=case["dir"]):
                root = OTHERS / case["dir"]
                before_root = root / "before"
                tracked = frozenset(case_file_name(p, before_root) for p in before_root.rglob("*") if p.is_file())
                anchor = rename_lawfiles.PathFormsAnchor(manifest["module"], tracked)
                rmap = rename_map.load_map(case["dir"], (root / "map.json").read_bytes())
                before = (before_root / case["file"]).read_bytes()
                after = (root / "after" / case["file"]).read_bytes()
                differ, refused = rename_lawfiles.compare_rule_j(case["file"], before, after, rmap, anchor)
                exit_class = 2 if refused else 1 if differ else 0
                self.assertEqual((exit_class, refused or differ), (case["exit"], case["lines"]))

    def _assert_cases(
        self, rule: str, at_least: int, judge: Callable[[dict, dict[str, str], dict[str, str], RenameMap], Judged]
    ) -> None:
        """Every case of rule through judge, which gives (refused, differ, the lines at exit 0)."""
        cases = [case for case in read_cases()["cases"] if case["rule"] == rule]
        self.assertGreaterEqual(len(cases), at_least, f"the {rule} cases had their chance")
        for case in cases:
            with self.subTest(case=case["dir"]):
                root = OTHERS / case["dir"]
                name = "map.py.json" if rule == "edit-scope" else "map.json"
                rmap = rename_map.load_map(case["dir"], (root / name).read_bytes())
                refused, differ, read = judge(case, read_tree(root / "before"), read_tree(root / "after"), rmap)
                exit_class = 2 if refused else 1 if differ else 0
                self.assertEqual((exit_class, refused or differ or read), (case["exit"], case["lines"]))

    def test_shared_others_fixtures_rule_t(self) -> None:
        def judge(case: dict, before: dict[str, str], after: dict[str, str], rmap: RenameMap) -> Judged:
            path = case["file"]
            differ, refused = rename_others.compare_rule_t(path, before[path], after[path], rmap)
            return refused, differ, []

        self._assert_cases("T", 15, judge)

    def test_shared_others_fixtures_rule_n(self) -> None:
        """Rule N with the case's other files as the nets' sources and the mutants taken as equal."""

        def judge(case: dict, before: dict[str, str], after: dict[str, str], rmap: RenameMap) -> Judged:
            forms = rename_nets.lawfiles_path_forms(rmap, read_cases()["module"], frozenset(before))
            sources = rename_nets.NetsSources(before=before, after=after, line_maps={}, path_forms=forms)
            nets = case["file"]
            differ, refused = rename_nets.compare_rule_n(
                before[nets].encode(), after[nets].encode(), rmap, sources, lambda *_: ("", "")
            )
            return refused, differ, []

        self._assert_cases("N", 3, judge)

    def test_shared_others_fixtures_other_files(self) -> None:
        def judge(_: dict, before: dict[str, str], after: dict[str, str], rmap: RenameMap) -> Judged:
            changed = frozenset(path for path in before if before[path] != after.get(path))
            judged = rename_others.judge_other_files(before, after, rmap, changed, renamecheck.compare_mutant_sides)
            return list(judged.refused), list(judged.differ), list(judged.read)

        self._assert_cases("other-files", 9, judge)

    def test_shared_others_fixtures_edit_scope(self) -> None:
        """The leftover scan's refusals, then the .py strings' refusals (rename_strings: a kept entry, a moved file's
        base name in a .py string)."""

        def judge(_: dict, before: dict[str, str], after: dict[str, str], rmap: RenameMap) -> Judged:
            def python_modules(side: dict[str, str]) -> dict[str, rename_scopes.PyModule]:
                return rename_scopes.index_modules({path: text for path, text in side.items() if path.endswith(".py")})

            index = python_modules(before)
            resolved, unresolved = rename_scopes.resolve_entries(index, rmap)
            self.assertEqual(unresolved, [])
            refused = rename_editscope.scan_refusals(index, before, after, rmap, resolved)[0]
            refused += rename_strings.string_refusals(index, python_modules(after), rmap, resolved, before, after)
            return refused, [], []

        self._assert_cases("edit-scope", 7, judge)


if __name__ == "__main__":
    unittest.main()


FLOOR_REGISTRY = (
    '{"schema": 1, "rows": [{"id": "unit", "expected_scope": ["git", "x"], "min_wants": 3}, '
    '{"id": "pytests-runner", "expected_scope": ["git", "y"], "min_wants": 86}]}'
)
FLOOR_LAW = (
    '{"schema": 1, "instruments": [{"id": "i-unit", "row": "unit", "min_wants": 3}, '
    '{"id": "i-runner", "row": "pytests-runner", "min_wants": 86}]}'
)


def floor_edit(file: str, pointer: str, from_: int, to: int) -> rename_map.LawEdit:
    """An integer min_wants edit of file at pointer."""
    return rename_map.LawEdit(file=file, from_=from_, to=to, pointer=pointer, has_pointer=True)


def floor_map(*edits: rename_map.LawEdit) -> rename_map.RenameMap:
    return rename_map.RenameMap(schema=2, commit="test: floors", edits=edits)


class IntegerEditTwinsTest(unittest.TestCase):
    """lawfiles_int_test.go, one method per Go case: an integer edit of a row's min_wants, and the pairing of a
    registry floor with its law instrument's."""

    def check_rule_j(self, before: str, after: str, rmap: rename_map.RenameMap) -> tuple[list[str], list[str]]:
        anchor = rename_lawfiles.PathFormsAnchor(MODULE, frozenset())
        return rename_lawfiles.compare_rule_j("gate/registry.json", before.encode(), after.encode(), rmap, anchor)

    def test_integer_floor_edit_is_applied(self) -> None:
        after = FLOOR_REGISTRY.replace('"min_wants": 86', '"min_wants": 85', 1)
        edit = floor_edit("gate/registry.json", "/rows/1/min_wants", 86, 85)
        self.assertEqual(self.check_rule_j(FLOOR_REGISTRY, after, floor_map(edit)), ([], []))
        self.assertEqual(
            self.check_rule_j(FLOOR_REGISTRY, after, floor_map()),
            (["gate/registry.json: /rows/1/min_wants: 86 → 85, want 86"], []),
        )

    def test_integer_edit_against_another_value_is_refused(self) -> None:
        after = FLOOR_REGISTRY.replace('"min_wants": 86', '"min_wants": 84', 1)
        edit = floor_edit("gate/registry.json", "/rows/1/min_wants", 85, 84)
        self.assertEqual(
            self.check_rule_j(FLOOR_REGISTRY, after, floor_map(edit)),
            ([], ["edits[0]: gate/registry.json /rows/1/min_wants holds 86, not 85"]),
        )

    def test_integer_edit_of_a_boolean_is_refused(self) -> None:
        before = FLOOR_REGISTRY.replace('"min_wants": 86', '"min_wants": true', 1)
        after = FLOOR_REGISTRY.replace('"min_wants": 86', '"min_wants": 2', 1)
        edit = floor_edit("gate/registry.json", "/rows/1/min_wants", 1, 2)
        self.assertEqual(
            self.check_rule_j(before, after, floor_map(edit)),
            ([], ["edits[0]: gate/registry.json /rows/1/min_wants holds true, not 1"]),
        )

    def test_integer_floor_edits_pair_across_registry_and_law(self) -> None:
        registry = floor_edit("gate/registry.json", "/rows/1/min_wants", 86, 85)
        law = floor_edit("gate/law.json", "/instruments/1/min_wants", 86, 85)
        other_row = floor_edit("gate/law.json", "/instruments/0/min_wants", 86, 85)
        nets = rename_map.LawEdit(file="gate/nets.json", from_="a", to="b")
        cases = {
            "paired": ((registry, law), []),
            "the law edit missing": (
                (registry,),
                [
                    "edits[0]: min_wants of row pytests-runner moves 86 → 85 in gate/registry.json and not in "
                    "gate/law.json"
                ],
            ),
            "the registry edit missing": (
                (nets, law),
                [
                    "edits[1]: min_wants of row pytests-runner moves 86 → 85 in gate/law.json and not in "
                    "gate/registry.json"
                ],
            ),
            "the law edit on another row": (
                (registry, other_row),
                [
                    "edits[0]: min_wants of row pytests-runner moves 86 → 85 in gate/registry.json and not in "
                    "gate/law.json",
                    "edits[1]: min_wants of row unit moves 86 → 85 in gate/law.json and not in gate/registry.json",
                ],
            ),
        }
        for name, (edits, want) in cases.items():
            with self.subTest(case=name):
                got = rename_lawfiles.min_wants_pair_refusals(
                    FLOOR_REGISTRY.encode(), FLOOR_LAW.encode(), floor_map(*edits)
                )
                self.assertEqual(got, want)

    def test_a_schema_1_map_holds_no_integer_edit(self) -> None:
        edit = {"file": "gate/registry.json", "pointer": "/rows/1/min_wants", "from": 86, "to": 85}
        with self.assertRaises(rename_map.MapError) as caught:
            loaded_map(edits=[edit], files=[{"from": "gate/zz/a.py", "to": "gate/zz/b.py"}])
        self.assertEqual(str(caught.exception), "map test: edits[0]: from must be a string")
