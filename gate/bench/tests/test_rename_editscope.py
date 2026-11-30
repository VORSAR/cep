"""The Python proof's edit scope (S1.1c-12 fix round, F-SCOPE; break-it P-E5): a literals or edits entry may rename a
run only where the leftover scan would flag the unedited old spelling: a qualified spelling of the object in the
entry's from, a distinctive old spelling, or a bare old spelling the scan applies at that place (the object's fixed
set). Expected values written by hand from FIX-ROUND.md's texts."""

import json
import unittest

from gate.bench import rename_scan, renamecheck

SMELLS = "gate/bench/smells.py"
KEY_ENTRY = {"module": "gate.bench.smells", "object": "key", "to": "finding_key"}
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
    rmap = renamecheck.load_map("m.json", json.dumps({"schema": 1, "commit": "c", **lists}).encode())
    index = renamecheck.index_modules(sources)
    resolved, refused = renamecheck.resolve_entries(index, rmap)
    if refused:
        raise AssertionError(refused)
    return rename_scan.scan_refusals(index, before_texts, after_texts, rmap, resolved)[0]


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
        sides = {WORKFLOW: "steps:\n  run: gate.bench.smells.key\n"}
        after = {WORKFLOW: "steps:\n  run: gate.bench.smells.finding_key\n"}
        literal = {"file": WORKFLOW, "line": 2, "from": "gate.bench.smells.key", "to": "gate.bench.smells.finding_key"}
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

    def test_the_same_edit_of_a_file_the_map_scans_is_a_rename(self) -> None:
        sides = {REGISTRY: REGISTRY_BEFORE}
        after = {REGISTRY: REGISTRY_BEFORE.replace('"key"', '"finding_key"')}
        lists = {"py": [KEY_ENTRY], "edits": [KEY_EDIT], "scan": [REGISTRY]}
        self.assertEqual(scan(SCOPED_SOURCES, sides, after, **lists), [])


if __name__ == "__main__":
    unittest.main()
