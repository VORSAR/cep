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


def scan(
    sources: dict[str, str],
    after_texts: dict[str, str],
    before_texts: dict[str, str] | None = None,
    **lists: object,
) -> tuple[list[str], list[str]]:
    """The scan's two lists; the before side's texts are the after side's unless given (an unchanged file)."""
    rmap = renamecheck.load_map("m.json", json.dumps({"schema": 1, "commit": "c", **lists}).encode())
    index = renamecheck.index_modules(sources)
    resolved, refused = renamecheck.resolve_entries(index, rmap)
    if refused:
        raise AssertionError(refused)
    before = after_texts if before_texts is None else before_texts
    return rename_scan.scan_refusals(index, before, after_texts, rmap, resolved)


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
        sources = {"gate/zz/spawn.py": "def go():\n    pass\n"}
        workflow = "jobs:\n  t:\n    run: python3 gate/zz/spawn.py\n    mod: gate.zz.spawn\n"
        moved = [{"from": "gate/zz/spawn.py", "to": "gate/zz/spawnner.py"}]
        refused, checked = scan(sources, {".github/workflows/ci.yml": workflow}, files=moved)
        self.assertEqual(
            refused,
            [
                'leftover .github/workflows/ci.yml:3: "gate/zz/spawn.py" (qualified)',
                'leftover .github/workflows/ci.yml:4: "gate.zz.spawn" (qualified)',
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

    def test_hash_comment_is_scanned_and_go_comment_is_not(self) -> None:
        """§2.10: a '#' comment of a non-Go text file is searched by the qualified needle; a Go comment never is."""
        workflow = "jobs:\n  # runs gate.bench.mutate.tail\n"
        main = 'package main\n\n// gate.bench.mutate.tail is the old name\nvar s = "gate.bench.mutate.tail"\n'
        refused, _ = scan(SCOPED_SOURCES, {"conf/ci.yml": workflow, "tools/x/main.go": main}, py=[TAIL_ENTRY])
        # tools/x/main.go:4's string is the witness that the Go file was scanned; its comment on line 3 is not a hit
        self.assertEqual(
            refused,
            [
                'leftover conf/ci.yml:2: "gate.bench.mutate.tail" (qualified)',
                'leftover tools/x/main.go:4: "gate.bench.mutate.tail" (qualified)',
            ],
        )

    def test_go_comment_is_not_scanned(self) -> None:
        main = 'package main\n\n// gate.bench.mutate.tail is the old name\nvar s = "gate.bench.mutate.tail"\n'
        refused, _ = scan(SCOPED_SOURCES, {"tools/x/main.go": main}, py=[TAIL_ENTRY])
        # the string on line 4 is the positive witness that the file was scanned; the comment on line 3 is not
        self.assertEqual(refused, ['leftover tools/x/main.go:4: "gate.bench.mutate.tail" (qualified)'])


def planting_nets(file: str, find: str) -> str:
    """A gate/nets.json of one net, G5-7-x, planting into file; its find on line 7."""
    return (
        '{\n  "schema": 1,\n  "nets": [\n    {\n      "id": "G5-7-x",\n'
        f'      "file": "{file}",\n      "find": "{find}"\n    }}\n  ]\n}}\n'
    )


class FixedSetStrings(unittest.TestCase):
    """§2.10's bare old spelling of a scoped object, whole word, in the fixed set's string values and code: the nets
    planting into the declaring module's file or a file referencing the object, the drivers naming the module, and
    the map's scan paths; (string) in a refusal."""

    def test_bare_name_left_in_net_planting_the_module_is_refused(self) -> None:
        nets = planting_nets(MUTATE, "    return tail()")
        refused, checked = scan(SCOPED_SOURCES, {"gate/nets.json": nets}, py=[TAIL_ENTRY])
        self.assertEqual(refused, ['leftover gate/nets.json:7: "tail" (string)'])
        self.assertEqual(checked, [SCOPED_REPORT])

    def test_bare_name_in_net_planting_elsewhere_is_equal(self) -> None:
        # other.py spells tail as its own parameter, which is not the object: the net is not in the fixed set
        nets = planting_nets("gate/bench/other.py", "    return tail")
        refused, checked = scan(SCOPED_SOURCES, {"gate/nets.json": nets}, py=[TAIL_ENTRY])
        self.assertEqual(refused, [])
        self.assertEqual(checked, [SCOPED_REPORT])

    def test_bare_name_left_in_net_planting_a_referencing_module_is_refused(self) -> None:
        """v4: a net planting into a file that holds a reference to the object at the before side."""
        sources = {**SCOPED_SOURCES, "gate/bench/user.py": "from gate.bench.mutate import tail\n\ntail()\n"}
        nets = planting_nets("gate/bench/user.py", "tail()")
        refused, _ = scan(sources, {"gate/nets.json": nets}, py=[TAIL_ENTRY])
        self.assertEqual(refused, ['leftover gate/nets.json:7: "tail" (string)'])

    def test_bare_name_left_in_driver_naming_the_module_is_refused(self) -> None:
        by_path = 'target = "gate/bench/mutate.py"\nfind = "tail()"\n'
        by_module = 'module = "gate.bench.mutate"\n\nfind = "tail()"\n'
        drivers = {"gate/proofs/drivers/by_path.toml": by_path, "gate/proofs/drivers/by_module.toml": by_module}
        refused, _ = scan(SCOPED_SOURCES, drivers, py=[TAIL_ENTRY])
        self.assertEqual(
            refused,
            [
                'leftover gate/proofs/drivers/by_module.toml:3: "tail" (string)',
                'leftover gate/proofs/drivers/by_path.toml:2: "tail" (string)',
            ],
        )

    def test_driver_naming_another_module_is_equal(self) -> None:
        drivers = {
            "gate/proofs/drivers/by_path.toml": 'target = "gate/bench/other.py"\nfind = "tail()"\n',
            "gate/proofs/drivers/by_module.toml": 'module = "gate.bench.mutate_more"\nfind = "tail()"\n',
        }
        refused, _ = scan(SCOPED_SOURCES, drivers, py=[TAIL_ENTRY])
        self.assertEqual(refused, [])

    def test_bare_name_in_scan_path_is_refused(self) -> None:
        # line 1's code is the positive witness; line 2's '#' comment is not searched by the bare spelling, and the
        # same text outside the scan paths is no hit
        workflow = "run: tail --all\n# the tail step\n"
        refused, _ = scan(
            SCOPED_SOURCES, {"conf/ci.yml": workflow, "conf/cd.yml": workflow}, py=[TAIL_ENTRY], scan=["conf/ci.yml"]
        )
        self.assertEqual(refused, ['leftover conf/ci.yml:1: "tail" (string)'])

    def test_bare_name_in_json_value_is_refused_and_in_key_is_not(self) -> None:
        config = '{\n  "tail": "x",\n  "step": "tail"\n}\n'
        refused, _ = scan(SCOPED_SOURCES, {"conf/m.json": config}, py=[TAIL_ENTRY], scan=["conf/m.json"])
        self.assertEqual(refused, ['leftover conf/m.json:3: "tail" (string)'])


KEPT_TOKEN = '"gate.bench.mutate.tail"'
WORKFLOW_BEFORE = f'jobs:\n  name: "other"\n  run: {KEPT_TOKEN}\n'
WORKFLOW_AFTER = f'# the kept job\njobs:\n  name: "other"\n  run: {KEPT_TOKEN}\n'  # line 3 moved to line 4


class KeptEntries(unittest.TestCase):
    """A source kept entry's before line is carried to the after side through the line diff, and its token by its
    place among the line's string tokens (scankept.go); an entry that names no occurrence is refused (Go's texts)."""

    def test_source_kept_carried_through_the_line_diff_is_equal(self) -> None:
        after = {"conf/ci.yml": WORKFLOW_AFTER}
        refused, _ = scan(SCOPED_SOURCES, after, py=[TAIL_ENTRY])
        # the positive witness: unkept, the occurrence on the moved line is a hit
        self.assertEqual(refused, ['leftover conf/ci.yml:4: "gate.bench.mutate.tail" (qualified)'])
        kept = {"file": "conf/ci.yml", "line": 3, "index": 0, "text": KEPT_TOKEN}
        refused, _ = scan(SCOPED_SOURCES, after, {"conf/ci.yml": WORKFLOW_BEFORE}, py=[TAIL_ENTRY], kept=[kept])
        self.assertEqual(refused, [])

    def test_unused_source_kept_is_refused(self) -> None:
        kept = {"file": "conf/ci.yml", "line": 2, "index": 0, "text": '"other"'}
        refused, _ = scan(
            SCOPED_SOURCES,
            {"conf/ci.yml": WORKFLOW_AFTER},
            {"conf/ci.yml": WORKFLOW_BEFORE},
            py=[TAIL_ENTRY],
            kept=[kept],
        )
        self.assertEqual(
            refused,
            [
                'leftover conf/ci.yml:4: "gate.bench.mutate.tail" (qualified)',
                "kept[0]: matches no occurrence of an old spelling at conf/ci.yml:2",
            ],
        )

    def test_kept_in_a_file_the_after_side_lacks_is_refused(self) -> None:
        kept = {"file": "docs/gone.md", "line": 1, "index": 0, "text": KEPT_TOKEN}
        refused, _ = scan(SCOPED_SOURCES, {"docs/guide.md": "nothing\n"}, py=[TAIL_ENTRY], kept=[kept])
        self.assertEqual(refused, ["kept[0]: matches no occurrence of an old spelling at docs/gone.md:1"])

    def test_unused_nets_kept_is_refused(self) -> None:
        nets = (
            '{\n  "schema": 1,\n  "nets": [\n    {\n      "id": "G5-7-x",\n'
            '      "guards": "plants gate.bench.mutate.tail; gate.bench.mutate.tail again"\n    }\n  ]\n}\n'
        )
        kept = {"file": "gate/nets.json", "net": "G5-7-x", "field": "guards", "index": 0, "context": "plants"}
        # two occurrences: index 2 names none, so the second occurrence stays a hit and the entry is refused
        refused, _ = scan(SCOPED_SOURCES, {"gate/nets.json": nets}, py=[TAIL_ENTRY], kept=[kept, {**kept, "index": 2}])
        self.assertEqual(
            refused,
            [
                'leftover gate/nets.json:6: "gate.bench.mutate.tail" (qualified)',
                "kept[1]: matches no occurrence in net G5-7-x guards",
            ],
        )

    def test_kept_in_rewrapped_block_is_refused(self) -> None:
        """keptLineMap: a changed block whose before and after line counts differ maps no line, so the entry names
        nothing: the occurrence is a hit and the entry is refused (Go's verdict)."""
        before = 'jobs:\n  run: "gate.bench.mutate.tail" --all --verbose\nend: 1\n'
        after = 'jobs:\n  run: "gate.bench.mutate.tail" --all\n    --verbose\nend: 1\n'
        kept = {"file": "conf/ci.yml", "line": 2, "index": 0, "text": KEPT_TOKEN}
        refused, _ = scan(SCOPED_SOURCES, {"conf/ci.yml": after}, {"conf/ci.yml": before}, py=[TAIL_ENTRY], kept=[kept])
        self.assertEqual(
            refused,
            [
                'leftover conf/ci.yml:2: "gate.bench.mutate.tail" (qualified)',
                "kept[0]: matches no occurrence of an old spelling at conf/ci.yml:2",
            ],
        )

    def test_kept_in_equal_count_block_is_used(self) -> None:
        before = 'jobs:\n  run: "gate.bench.mutate.tail" --all --verbose\nend: 1\n'
        after = 'jobs:\n  run: "gate.bench.mutate.tail" --every\nend: 1\n'
        kept = {"file": "conf/ci.yml", "line": 2, "index": 0, "text": KEPT_TOKEN}
        refused, _ = scan(SCOPED_SOURCES, {"conf/ci.yml": after}, {"conf/ci.yml": before}, py=[TAIL_ENTRY], kept=[kept])
        self.assertEqual(refused, [])

    def test_kept_naming_a_scoped_bare_spelling_is_used(self) -> None:
        """Go's bare needle marks a kept entry used whether or not it is searched there: a scoped spelling's kept
        occurrence is an occurrence of an old spelling, not a stale entry."""
        kept = {"file": "conf/ci.yml", "line": 1, "index": 0, "text": '"tail"'}
        refused, _ = scan(SCOPED_SOURCES, {"conf/ci.yml": 'step: "tail"\n'}, py=[TAIL_ENTRY], kept=[kept])
        self.assertEqual(refused, [])


class MovedModuleBareName(unittest.TestCase):
    """Fix round F-PKG-PY: a moved module's bare name left in a scan-listed file is a leftover unless kept."""

    def refused(self, text: str, **lists: object) -> list[str]:
        sources = {"gate/zz/spawn.py": "def go():\n    pass\n"}
        moved = [{"from": "gate/zz/spawn.py", "to": "gate/zz/process_group.py"}]
        return scan(sources, {"conf/ci.yml": text}, files=moved, **lists)[0]

    def test_left_in_a_scanned_file_is_refused(self) -> None:
        got = self.refused("run: spawn\n", scan=["conf/ci.yml"])
        self.assertEqual(got, ['leftover conf/ci.yml:1: "spawn" (string)'])

    def test_left_in_a_file_not_scanned_is_equal(self) -> None:
        self.assertEqual(self.refused("run: spawn\n"), [])

    def test_kept_in_a_scanned_file_is_equal(self) -> None:
        kept = {"file": "conf/ci.yml", "line": 1, "index": 0, "text": '"spawn"'}
        self.assertEqual(self.refused('run: "spawn"\n', scan=["conf/ci.yml"], kept=[kept]), [])

    def test_the_same_name_in_another_directory_is_no_rename(self) -> None:
        sources = {"gate/zz/spawn.py": "def go():\n    pass\n"}
        moved = [{"from": "gate/zz/spawn.py", "to": "gate/yy/spawn.py"}]
        got = scan(sources, {"conf/ci.yml": "run: spawn\n"}, files=moved, scan=["conf/ci.yml"])
        self.assertEqual(got, ([], []))


if __name__ == "__main__":
    unittest.main()


class MovedFileBaseName(unittest.TestCase):
    """Fix round E-1: a moved file's old base name as a whole path segment in a string of any non-Markdown file is a
    leftover (needle kind string, every file's bare spans) when the directory spelled before it and the old directory
    end in the same segments; the Go proof's baseNameOccurrences and its messages."""

    def test_base_name_occurrences_match_the_go_table(self) -> None:
        # TestBaseNameOccurrences (tools/astequal/scanmoves_test.go), base z.go in directory p, and its computed-prefix
        # case: one trailing '/', then one leading '/', then a leading "./" leave the spelled directory.
        table = (
            ("z.go", 1),
            ("p/z.go", 1),
            ("./p/z.go", 1),
            ("d/p/z.go", 1),
            ("q/z.go", 0),
            ("bz.go", 0),
            ("z.go.orig", 0),
            ("z.go z.go", 2),
            ("/p/z.go", 1),
            ("x}/p/z.go", 1),
            ("/other/z.go", 0),
            ("/q/z.go", 0),
            # a ".." climbing above what the string spells leaves the directory unknown: a hit (re-break E-RB2G-1)
            ("../z.go", 1),
            ("../p/z.go", 1),
            ("../../q/z.go", 1),
            ("q/../p/z.go", 1),
            ("p/../q/z.go", 0),
            ("p/./z.go", 1),
            ("q/./z.go", 0),
        )
        for text, want in table:
            with self.subTest(text=text):
                self.assertEqual(len(rename_scan.base_name_occurrences(text, "p", "z.go")), want)
        computed = rename_scan.base_name_occurrences('f"{x}/canary/sorter.py"', "gate/canary", "sorter.py")
        self.assertEqual(len(computed), 1)
        relative = rename_scan.base_name_occurrences('"../data/sample.go"', "tools/relprobe/data", "sample.go")
        self.assertEqual(len(relative), 1)

    def refused(self, after_texts: dict[str, str], **lists: object) -> list[str]:
        sources = {"gate/zz/spawn.py": "def go():\n    pass\n"}
        moved = [{"from": "gate/zz/spawn.py", "to": "gate/zz/process_group.py"}]
        return scan(sources, after_texts, files=moved, **lists)[0]

    def test_base_name_left_in_json_value_is_refused(self) -> None:
        for value in ('["python3", "spawn.py"]', '"zz/spawn.py"', '"./zz/spawn.py:3"'):
            with self.subTest(value=value):
                got = self.refused({"conf/x.json": f'{{"cmd": {value}}}\n'})
                self.assertEqual(got, ['leftover conf/x.json:1: "spawn.py" (string)'])

    def test_base_name_of_another_directory_key_or_markdown_is_no_hit(self) -> None:
        # the positive witness: test_base_name_left_in_json_value_is_refused, the same harness
        texts = {
            "conf/x.json": '{"a": "gate/runner/spawn.py", "b": "myspawn.py", "spawn.py": 1, "c": "spawn.pyc"}\n',
            "docs/x.md": "Run `spawn.py` here.\n",
        }
        self.assertEqual(self.refused(texts), [])

    def test_base_name_kept_is_equal(self) -> None:
        kept = {"file": "conf/x.yml", "line": 1, "index": 0, "text": '"spawn.py"'}
        self.assertEqual(self.refused({"conf/x.yml": 'cmd: "spawn.py"\n'}, kept=[kept]), [])
