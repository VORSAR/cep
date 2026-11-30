"""The Python proof's leftover scan outside .py files (S1.1c-12 design note v4 §2.10): the qualified needles, the
distinctive old spellings, checked documents, kept nets occurrences and Go comments. Expected values written by hand
from the note."""

import json
import unittest

from gate.bench import rename_scan, renamecheck

MUTATE = "gate/bench/mutate.py"
TAIL_ENTRY = {"module": "gate.bench.mutate", "object": "tail", "to": "output_tails"}
# tail is scoped: other.py declares a parameter tail and reads it, two identifier tokens of another object.
SCOPED_SOURCES = {
    MUTATE: "def tail():\n    pass\n",
    "gate/bench/other.py": "def f(tail):\n    return tail\n",
}
SCOPED_REPORT = "scoped: tail (2 other uses)"


def scan(sources: dict[str, str], after_texts: dict[str, str], **lists: object) -> tuple[list[str], list[str]]:
    rmap = renamecheck.load_map("m.json", json.dumps({"schema": 1, "commit": "c", **lists}).encode())
    index = renamecheck.index_modules(sources)
    resolved, refused = renamecheck.resolve_entries(index, rmap)
    if refused:
        raise AssertionError(refused)
    return rename_scan.scan_refusals(index, after_texts, rmap, resolved)


class QualifiedNeedles(unittest.TestCase):
    def test_dotted_module_name_left_in_registry_is_refused(self) -> None:
        registry = '{\n  "rows": [\n    {"check": "gate.bench.mutate.tail"}\n  ]\n}\n'
        refused, checked = scan(SCOPED_SOURCES, {"gate/registry.json": registry}, py=[TAIL_ENTRY])
        self.assertEqual(refused, ['leftover gate/registry.json:3: "gate.bench.mutate.tail" (qualified)'])
        self.assertEqual(checked, [SCOPED_REPORT])

    def test_dotted_module_name_updated_is_equal(self) -> None:
        registry = '{\n  "rows": [\n    {"check": "gate.bench.mutate.output_tails"}\n  ]\n}\n'
        refused, checked = scan(SCOPED_SOURCES, {"gate/registry.json": registry}, py=[TAIL_ENTRY])
        self.assertEqual(refused, [])
        self.assertEqual(checked, [SCOPED_REPORT])

    def test_module_alias_spelling_left_in_toml_is_refused(self) -> None:
        sources = {**SCOPED_SOURCES, "gate/bench/user.py": "from gate.bench import mutate as mutating\n"}
        refused, _ = scan(sources, {"conf/x.toml": "a = 1\nrun = 'mutating.tail'\n"}, py=[TAIL_ENTRY])
        self.assertEqual(refused, ['leftover conf/x.toml:2: "mutating.tail" (qualified)'])

    def test_moved_module_old_path_left_in_yaml_is_refused(self) -> None:
        sources = {"gate/bench/gorun.py": "def go():\n    pass\n"}
        workflow = "jobs:\n  t:\n    run: python3 gate/bench/gorun.py\n    mod: gate.bench.gorun\n"
        moved = [{"from": "gate/bench/gorun.py", "to": "gate/bench/gorunner.py"}]
        refused, checked = scan(sources, {".github/workflows/ci.yml": workflow}, files=moved)
        self.assertEqual(
            refused,
            [
                'leftover .github/workflows/ci.yml:3: "gate/bench/gorun.py" (qualified)',
                'leftover .github/workflows/ci.yml:4: "gate.bench.gorun" (qualified)',
            ],
        )
        self.assertEqual(checked, [])


class DistinctiveSpellings(unittest.TestCase):
    def test_distinctive_name_left_in_markdown_is_refused(self) -> None:
        sources = {MUTATE: "def tail_lines():\n    pass\n\n\nx = tail_lines()\n"}
        entry = {"module": "gate.bench.mutate", "object": "tail_lines", "to": "output_tails"}
        guide = "# Guide\n\nCall tail_lines to read the end.\n"
        refused, checked = scan(sources, {"docs/guide.md": guide}, py=[entry])
        self.assertEqual(refused, ['leftover docs/guide.md:3: "tail_lines" (distinctive)'])
        self.assertEqual(checked, ["distinctive: tail_lines"])

    def test_scoped_name_in_markdown_is_equal(self) -> None:
        guide = "# Guide\n\nCall tail to read the end.\n"
        refused, checked = scan(SCOPED_SOURCES, {"docs/guide.md": guide}, py=[TAIL_ENTRY])
        self.assertEqual(refused, [])
        self.assertEqual(checked, [SCOPED_REPORT])

    def test_go_identifier_makes_the_spelling_scoped(self) -> None:
        sources = {MUTATE: "def tail_lines():\n    pass\n"}
        entry = {"module": "gate.bench.mutate", "object": "tail_lines", "to": "output_tails"}
        after = {"tools/x/main.go": "package main\n\nvar tail_lines = 1\n", "docs/guide.md": "tail_lines\n"}
        refused, checked = scan(sources, after, py=[entry])
        self.assertEqual(refused, [])
        self.assertEqual(checked, ["scoped: tail_lines (1 other uses)"])


class Exemptions(unittest.TestCase):
    def test_leftover_in_checked_document_is_checked(self) -> None:
        record = "docs/sprints/s1-1c-7-record.md"
        refused, checked = scan(
            SCOPED_SOURCES, {record: "Ran gate.bench.mutate.tail.\n"}, py=[TAIL_ENTRY], checked=[record]
        )
        self.assertEqual(refused, [])
        self.assertEqual(checked, [SCOPED_REPORT, f"checked {record}:1: gate.bench.mutate.tail"])

    def test_kept_nets_occurrence_is_equal(self) -> None:
        nets = (
            '{\n  "schema": 1,\n  "nets": [\n    {\n      "id": "G5-7-x",\n'
            '      "guards": "plants gate.bench.mutate.tail; gate.bench.mutate.tail again"\n    }\n  ]\n}\n'
        )
        kept = {"file": "gate/nets.json", "net": "G5-7-x", "field": "guards", "index": 0, "context": "plants"}
        refused, _ = scan(SCOPED_SOURCES, {"gate/nets.json": nets}, py=[TAIL_ENTRY], kept=[kept])
        # the positive witness: the second occurrence, not kept, is a hit on the same line
        self.assertEqual(refused, ['leftover gate/nets.json:6: "gate.bench.mutate.tail" (qualified)'])
        refused, _ = scan(SCOPED_SOURCES, {"gate/nets.json": nets}, py=[TAIL_ENTRY], kept=[kept, {**kept, "index": 1}])
        self.assertEqual(refused, [])

    def test_go_comment_is_not_scanned(self) -> None:
        main = 'package main\n\n// gate.bench.mutate.tail is the old name\nvar s = "gate.bench.mutate.tail"\n'
        refused, _ = scan(SCOPED_SOURCES, {"tools/x/main.go": main}, py=[TAIL_ENTRY])
        # the string on line 4 is the positive witness that the file was scanned; the comment on line 3 is not
        self.assertEqual(refused, ['leftover tools/x/main.go:4: "gate.bench.mutate.tail" (qualified)'])


if __name__ == "__main__":
    unittest.main()
