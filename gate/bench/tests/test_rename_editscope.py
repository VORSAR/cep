"""The Python proof's edit scope (S1.1c-12 fix round, F-SCOPE; break-it P-E5): a literals or edits entry may rename a
run only where the leftover scan would flag the unedited old spelling: a qualified spelling of the object in the
entry's from, a distinctive old spelling, or a bare old spelling the scan applies at that place (the object's fixed
set). Expected values written by hand from FIX-ROUND.md's texts."""

import json
import unittest

from gate.bench import rename_editscope, rename_map, rename_scopes

SMELLS = "gate/zz/lint.py"
KEY_ENTRY = {"module": "gate.zz.lint", "object": "key", "to": "finding_key"}
# key is scoped: other.py declares a parameter key and reads it, two identifier tokens of another object.
SCOPED_SOURCES = {SMELLS: "def key():\n    pass\n", "gate/bench/other.py": "def f(key):\n    return key\n"}
DISTINCTIVE_SOURCES = {SMELLS: "def key():\n    pass\n"}
WORKFLOW = "conf/cache.yml"
WORKFLOW_BEFORE = "steps:\n  key: tools-x\n"
KEY_LITERAL = {"file": WORKFLOW, "line": 2, "from": "key", "to": "finding_key"}
REGISTRY = "gate/registry.json"
REGISTRY_BEFORE = '{\n  "rows": [\n    {"command": ["key"]}\n  ]\n}\n'
KEY_EDIT = {"file": REGISTRY, "pointer": "/rows/0/command/0", "from": "key", "to": "finding_key"}


def scan(
    sources: dict[str, str], before_texts: dict[str, str], after_texts: dict[str, str], **lists: object
) -> list[str]:
    """The scan's refused list for one map over the given sides."""
    rmap = rename_map.load_map("m.json", json.dumps({"schema": 1, "commit": "c", **lists}).encode())
    index = rename_scopes.index_modules(sources)
    resolved, refused = rename_scopes.resolve_entries(index, rmap)
    if refused:
        raise AssertionError(refused)
    return rename_editscope.scan_refusals(index, before_texts, after_texts, rmap, resolved)[0]


def workflow_after(before: str) -> str:
    return before.replace("  key:", "  finding_key:")


class LiteralsOutsideTheScan(unittest.TestCase):
    def test_a_scoped_yaml_key_outside_the_fixed_set_is_refused(self) -> None:
        sides = {WORKFLOW: WORKFLOW_BEFORE}
        refused = scan(
            SCOPED_SOURCES, sides, {WORKFLOW: workflow_after(WORKFLOW_BEFORE)}, py=[KEY_ENTRY], literals=[KEY_LITERAL]
        )
        self.assertEqual(
            refused,
            [
                'literals[0]: conf/cache.yml:2: "key" → "finding_key" is outside the leftover scan of key'
                " (not qualified, not distinctive, conf/cache.yml not in its fixed set)"
            ],
        )

    def test_the_same_literal_in_a_file_the_map_scans_is_a_rename(self) -> None:
        sides = {WORKFLOW: WORKFLOW_BEFORE}
        after = {WORKFLOW: workflow_after(WORKFLOW_BEFORE)}
        lists = {"py": [KEY_ENTRY], "literals": [KEY_LITERAL], "scan": [WORKFLOW]}
        self.assertEqual(scan(SCOPED_SOURCES, sides, after, **lists), [])

    def test_the_same_literal_of_a_distinctive_spelling_is_a_rename(self) -> None:
        sides = {WORKFLOW: WORKFLOW_BEFORE}
        after = {WORKFLOW: workflow_after(WORKFLOW_BEFORE)}
        lists = {"py": [KEY_ENTRY], "literals": [KEY_LITERAL]}
        self.assertEqual(scan(DISTINCTIVE_SOURCES, sides, after, **lists), [])

    def test_a_qualified_dotted_spelling_in_from_is_a_rename(self) -> None:
        sides = {WORKFLOW: "steps:\n  run: gate.zz.lint.key\n"}
        after = {WORKFLOW: "steps:\n  run: gate.zz.lint.finding_key\n"}
        literal = {"file": WORKFLOW, "line": 2, "from": "gate.zz.lint.key", "to": "gate.zz.lint.finding_key"}
        self.assertEqual(scan(SCOPED_SOURCES, sides, after, py=[KEY_ENTRY], literals=[literal]), [])


class EditsOutsideTheScan(unittest.TestCase):
    def test_a_scoped_bare_registry_value_outside_the_fixed_set_is_refused(self) -> None:
        sides = {REGISTRY: REGISTRY_BEFORE}
        after = {REGISTRY: REGISTRY_BEFORE.replace('"key"', '"finding_key"')}
        self.assertEqual(
            scan(SCOPED_SOURCES, sides, after, py=[KEY_ENTRY], edits=[KEY_EDIT]),
            [
                'edits[0]: gate/registry.json /rows/0/command/0: "key" → "finding_key" is outside the leftover scan'
                " of key (not qualified, not distinctive, gate/registry.json not in its fixed set)"
            ],
        )

    def test_a_nets_value_outside_the_fixed_set_names_its_net_and_field(self) -> None:
        edit = {"file": "gate/nets.json", "net": "G2-2-type", "field": "find", "from": "key", "to": "finding_key"}
        self.assertEqual(
            scan(SCOPED_SOURCES, {}, {}, py=[KEY_ENTRY], edits=[edit]),
            [
                'edits[0]: gate/nets.json G2-2-type find: "key" → "finding_key" is outside the leftover scan of key'
                " (not qualified, not distinctive, gate/nets.json not in its fixed set)"
            ],
        )

    def test_the_same_edit_of_a_file_the_map_scans_is_a_rename(self) -> None:
        sides = {REGISTRY: REGISTRY_BEFORE}
        after = {REGISTRY: REGISTRY_BEFORE.replace('"key"', '"finding_key"')}
        lists = {"py": [KEY_ENTRY], "edits": [KEY_EDIT], "scan": [REGISTRY]}
        self.assertEqual(scan(SCOPED_SOURCES, sides, after, **lists), [])


LABELS = "gate/bench/labels.py"
KEY_STRING_LITERAL = {"file": LABELS, "line": 1, "from": '"key"', "to": '"finding_key"'}


def renamed_after(before: dict[str, str], old: str, new: str) -> dict[str, str]:
    """The after side: every file's old spelling replaced (a Python file's text is skipped by the non-.py scan)."""
    return {path: text.replace(old, new) for path, text in before.items()}


class PythonLiteralsOutsideTheStringScan(unittest.TestCase):
    """A .py literals entry is covered only where rename_strings would report the unedited string (F-SCOPE (c))."""

    def test_a_scoped_bare_string_in_a_module_outside_the_scope_is_refused(self) -> None:
        sources = {**SCOPED_SOURCES, LABELS: 'NAME = "key"\n'}
        after = renamed_after({LABELS: sources[LABELS]}, '"key"', '"finding_key"')
        self.assertEqual(
            scan(sources, sources, after, py=[KEY_ENTRY], literals=[KEY_STRING_LITERAL]),
            [
                'literals[0]: gate/bench/labels.py:1: "key" → "finding_key" is outside the leftover scan of key'
                " (not qualified, not distinctive, gate/bench/labels.py not in its fixed set)"
            ],
        )

    def test_a_docstring_of_the_declaring_module_is_refused(self) -> None:
        sources = {**SCOPED_SOURCES, SMELLS: 'def key():\n    """The key."""\n'}
        literal = {"file": SMELLS, "line": 2, "from": "The key.", "to": "The finding_key."}
        after = {SMELLS: 'def finding_key():\n    """The finding_key."""\n'}
        self.assertEqual(
            scan(sources, sources, after, py=[KEY_ENTRY], literals=[literal]),
            [
                'literals[0]: gate/zz/lint.py:2: "key" → "finding_key" is outside the leftover scan of key'
                " (not qualified, not distinctive, gate/zz/lint.py not in its fixed set)"
            ],
        )

    def test_the_same_string_in_the_declaring_module_is_a_rename(self) -> None:
        sources = {**SCOPED_SOURCES, SMELLS: 'def key():\n    pass\nNAME = "key"\n'}
        literal = {**KEY_STRING_LITERAL, "file": SMELLS, "line": 3}
        after = {SMELLS: 'def finding_key():\n    pass\nNAME = "finding_key"\n'}
        self.assertEqual(scan(sources, sources, after, py=[KEY_ENTRY], literals=[literal]), [])

    def test_the_same_string_in_a_module_that_uses_the_declaring_one_is_a_rename(self) -> None:
        sources = {**SCOPED_SOURCES, LABELS: 'from gate.zz import lint\nNAME = "key"\nlint.key()\n'}
        literal = {**KEY_STRING_LITERAL, "line": 2}
        after = renamed_after({LABELS: sources[LABELS]}, '"key"', '"finding_key"')
        self.assertEqual(scan(sources, sources, after, py=[KEY_ENTRY], literals=[literal]), [])

    def test_the_same_string_of_a_distinctive_spelling_is_a_rename(self) -> None:
        sources = {**DISTINCTIVE_SOURCES, LABELS: 'NAME = "key"\n'}
        after = renamed_after({LABELS: sources[LABELS]}, '"key"', '"finding_key"')
        self.assertEqual(scan(sources, sources, after, py=[KEY_ENTRY], literals=[KEY_STRING_LITERAL]), [])

    def test_a_qualified_dotted_string_in_from_is_a_rename(self) -> None:
        sources = {**SCOPED_SOURCES, LABELS: 'NAME = "gate.zz.lint.key"\n'}
        literal = {
            "file": LABELS,
            "line": 1,
            "from": '"gate.zz.lint.key"',
            "to": '"gate.zz.lint.finding_key"',
        }
        after = renamed_after({LABELS: sources[LABELS]}, "lint.key", "lint.finding_key")
        self.assertEqual(scan(sources, sources, after, py=[KEY_ENTRY], literals=[literal]), [])


GORUN = "gate/zz/spawn.py"
PROCESS_GROUP = "gate/zz/process_group.py"
TEST_GORUN = "gate/zz/tests/test_spawn.py"
GORUN_MOVE = {"from": GORUN, "to": PROCESS_GROUP}


class MovedPythonModuleBareName(unittest.TestCase):
    """Fix round F-PKG-PY: a moved module's bare name is a needle in the map's scan list only (row G5-11's shape)."""

    def edit_scope(self, literal: dict[str, object], *scanned: str) -> list[str]:
        sources = {
            GORUN: 'def go():\n    return "spawn-"\n',
            TEST_GORUN: 'CODE = "import spawn"\n',
            WORKFLOW: "steps:\n  run: spawn\n",
        }
        after = {WORKFLOW: "steps:\n  run: process_group\n"}
        lists: dict[str, object] = {"files": [GORUN_MOVE], "literals": [literal]}
        if scanned:
            lists["scan"] = list(scanned)
        return scan(sources, sources, after, **lists)

    def test_a_python_string_of_a_scanned_file_is_a_rename(self) -> None:
        literal = {"file": TEST_GORUN, "line": 1, "from": "import spawn", "to": "import process_group"}
        self.assertEqual(self.edit_scope(literal, TEST_GORUN), [])

    def test_a_python_string_of_a_file_not_scanned_is_refused(self) -> None:
        literal = {"file": TEST_GORUN, "line": 1, "from": "import spawn", "to": "import process_group"}
        self.assertEqual(
            self.edit_scope(literal, WORKFLOW),
            [
                'literals[0]: gate/zz/tests/test_spawn.py:1: "spawn" → "process_group" is outside the leftover scan'
                " of spawn (not qualified, not distinctive, gate/zz/tests/test_spawn.py not in its fixed set)"
            ],
        )

    def test_a_string_of_the_moved_module_itself_scanned_by_its_new_path_is_a_rename(self) -> None:
        literal = {"file": PROCESS_GROUP, "line": 2, "from": '"spawn-"', "to": '"process_group-"'}
        self.assertEqual(self.edit_scope(literal, PROCESS_GROUP), [])

    def test_a_line_of_a_scanned_yaml_file_is_a_rename(self) -> None:
        literal = {"file": WORKFLOW, "line": 2, "from": "spawn", "to": "process_group"}
        self.assertEqual(self.edit_scope(literal, WORKFLOW), [])

    def test_a_line_of_a_yaml_file_not_scanned_is_refused(self) -> None:
        literal = {"file": WORKFLOW, "line": 2, "from": "spawn", "to": "process_group"}
        self.assertEqual(
            self.edit_scope(literal),
            [
                'literals[0]: conf/cache.yml:2: "spawn" → "process_group" is outside the leftover scan of spawn'
                " (not qualified, not distinctive, conf/cache.yml not in its fixed set)"
            ],
        )


CONF = "conf/x.json"


class MovedFileBaseNameLiteral(unittest.TestCase):
    """Fix round E-1: a non-.py literal renaming a moved file's old base name is covered where the leftover scan
    reports that base name (its spelled directory agrees with the old one), and refused for another directory's file."""

    def edit_scope(self, value: str, renamed: str) -> list[str]:
        sources = {GORUN: "def go():\n    pass\n"}
        before = {CONF: f'{{"cmd": ["python3", "{value}"]}}\n'}
        after = {CONF: f'{{"cmd": ["python3", "{renamed}"]}}\n'}
        literal = {"file": CONF, "line": 1, "from": f'"{value}"', "to": f'"{renamed}"'}
        return scan(sources, before, after, files=[GORUN_MOVE], literals=[literal])

    def test_a_json_value_the_scan_reports_is_a_rename(self) -> None:
        self.assertEqual(self.edit_scope("zz/spawn.py", "zz/process_group.py"), [])
        self.assertEqual(self.edit_scope("spawn.py", "process_group.py"), [])

    def test_another_directorys_file_of_the_same_name_is_refused(self) -> None:
        self.assertEqual(
            self.edit_scope("gate/runner/spawn.py", "gate/runner/process_group.py"),
            [
                'literals[0]: conf/x.json:1: "spawn" → "process_group" is outside the leftover scan of spawn'
                " (not qualified, not distinctive, conf/x.json not in its fixed set)"
            ],
        )


if __name__ == "__main__":
    unittest.main()
