"""The Python rename proof's other changed files (the changed-file table and rule T): each path git diff names judged by
one rule, through compare(); the expected lines are tools/astequal/others.go's texts, with no prefix (the command line
adds "renamecheck: ")."""

import json
import unittest

from gate.bench import rename_map, rename_others, rename_scopes, rename_strings, renamecheck
from gate.bench.rename_map import RenameMap
from gate.bench.renamecheck import Verdict

A = "gate/canary/a.py"
PAIR = "def first():\n    return 1\n\n\ndef second():\n    return 2\n\n\ndef use():\n    return first() - second()\n"
RENAMED = PAIR.replace("first", "third")
PLAN = "gate/canary/plan.yaml"
PLAN_BEFORE = 'step: "first"\nother: 1\n'
PLAN_AFTER = 'step: "third"\nother: 1\n'
LISTED = (("gate/canary/plan.yaml", 1, '"first"', '"third"'),)


def _map(literals: tuple[tuple[str, int, str, str], ...] = (), text: tuple[str, ...] = ()) -> RenameMap:
    """A map renaming gate.canary.a's first to third, with literals[] (file, line, from, to) and text[] files."""
    data: dict[str, object] = {
        "schema": 1,
        "commit": "refactor: names",
        "py": [{"module": "gate.canary.a", "object": "first", "to": "third"}],
    }
    if literals:
        data["literals"] = [{"file": f, "line": n, "from": b, "to": a} for f, n, b, a in literals]
    if text:
        data["text"] = [{"file": f, "test": "TestRegenerate", "why": "regenerated"} for f in text]
    return rename_map.load_map("test", json.dumps(data).encode())


def _compare(before: dict[str, str], after: dict[str, str], rmap: RenameMap) -> Verdict:
    """compare() of the renamed module plus the given other files; changed = every path on one side only or
    differing."""
    before, after = {A: PAIR, **before}, {A: RENAMED, **after}
    changed = frozenset(p for p in before.keys() | after.keys() if before.get(p) != after.get(p))
    return renamecheck.compare(before, after, rmap, changed)


class RuleTTest(unittest.TestCase):
    """Rule T: the after bytes are the before bytes with the file's literals entries applied."""

    def test_rule_t_listed_driver_is_equal(self) -> None:
        verdict = _compare({PLAN: PLAN_BEFORE}, {PLAN: PLAN_AFTER}, _map(literals=LISTED))
        self.assertEqual((verdict.refused, verdict.differ, verdict.read), ((), (), ()))
        self.assertEqual(verdict.renamed, 1)

    def test_rule_t_unlisted_change_is_refused(self) -> None:
        verdict = _compare({PLAN: PLAN_BEFORE}, {PLAN: PLAN_AFTER}, _map())
        self.assertEqual(verdict.refused, ("gate/canary/plan.yaml changed and is neither compared nor listed",))

    def test_rule_t_other_change_is_unequal(self) -> None:
        after = PLAN_AFTER.replace("other: 1", "other: 2")
        verdict = _compare({PLAN: PLAN_BEFORE}, {PLAN: after}, _map(literals=LISTED))
        self.assertEqual(verdict.refused, ())
        self.assertEqual(
            verdict.differ, ("gate/canary/plan.yaml:2: differs from the before side with its literals applied",)
        )

    def test_rule_t_literal_not_found_is_refused(self) -> None:
        literals = (("gate/canary/plan.yaml", 2, '"first"', '"third"'),)
        verdict = _compare({PLAN: PLAN_BEFORE}, {PLAN: PLAN_AFTER}, _map(literals=literals))
        self.assertEqual(verdict.refused, ('literals[0]: ""first"" not found in gate/canary/plan.yaml:2',))

    def test_rule_t_literal_that_is_no_rename_is_refused(self) -> None:
        literals = (("gate/canary/plan.yaml", 1, '"first"', '"fourth"'),)
        after = PLAN_AFTER.replace("third", "fourth")
        verdict = _compare({PLAN: PLAN_BEFORE}, {PLAN: after}, _map(literals=literals))
        self.assertEqual(len(verdict.refused), 1)
        self.assertTrue(
            verdict.refused[0].startswith('literals[0]: ""first"" → ""fourth"" is not a rename under this map ('),
            verdict.refused,
        )


class ChangedFileRuleTest(unittest.TestCase):
    """Every other changed path is judged by exactly one row of the changed-file table."""

    def test_markdown_is_read_by_the_reviewers(self) -> None:
        verdict = _compare({"docs/x.md": "first\n"}, {"docs/x.md": "third\n"}, _map())
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))
        self.assertEqual(verdict.read, ("read by the reviewers: docs/x.md",))

    def test_python_owned_testdata_is_refused(self) -> None:
        before = {"gate/canary/testdata/plan.json": "[1]\n", "gate/canary/plan.golden": "1\n"}
        after = {"gate/canary/testdata/plan.json": "[2]\n", "gate/canary/plan.golden": "2\n"}
        verdict = _compare(before, after, _map())
        self.assertEqual(
            verdict.refused,
            (
                "gate/canary/plan.golden is Python-owned; no Python test regenerates a file",
                "gate/canary/testdata/plan.json is Python-owned; no Python test regenerates a file",
            ),
        )

    def test_go_file_under_python_map_is_refused(self) -> None:
        paths = ("api/exports.golden", "internal/event/skip.go", "tools/shape/testdata/corpus.golden")
        verdict = _compare({p: "first\n" for p in paths}, {p: "third\n" for p in paths}, _map())
        self.assertEqual(verdict.refused, tuple(f"{p}: a Python map cannot change it" for p in paths))

    def test_nets_file_judged_by_rule_n(self) -> None:
        verdict = _compare({"gate/nets.json": "[1]\n"}, {"gate/nets.json": "[2]\n"}, _map())
        self.assertEqual((verdict.refused, verdict.differ), ((), ("gate/nets.json: the top level is not an object",)))

    def test_unpaired_added_path_is_refused(self) -> None:
        added = {
            "docs/notes.txt": "first\n",
            "gate/canary/z.py": "VALUE = 1\n",
            "docs/sprints/s1-1c-12-renames/TP-1.json": "{}\n",
        }
        verdict = _compare({}, added, _map())
        self.assertEqual(
            verdict.refused,
            (
                "docs/notes.txt is added or deleted and no files or packages entry pairs it",
                "gate/canary/z.py is added or deleted and no files or packages entry pairs it",
            ),
        )

    def test_a_schema_2_map_is_the_map_and_a_misnamed_one_is_not(self) -> None:
        added = {
            "docs/sprints/s1-1c-13-renames/TR-1.json": "{}\n",
            "docs/sprints/s1-1c-13-renames/Q-1.json": "{}\n",
        }
        verdict = _compare({}, added, _map())
        self.assertEqual(
            verdict.refused,
            ("docs/sprints/s1-1c-13-renames/Q-1.json is added or deleted and no files or packages entry pairs it",),
        )

    def test_deleted_path_is_refused(self) -> None:
        verdict = _compare({"docs/notes.txt": "first\n"}, {}, _map())
        self.assertEqual(
            verdict.refused, ("docs/notes.txt is added or deleted and no files or packages entry pairs it",)
        )

    def test_text_entry_for_python_owned_file_is_refused(self) -> None:
        with self.assertRaises(rename_map.MapError) as caught:
            _map(text=("gate/canary/testdata/plan.golden",))
        self.assertEqual(
            str(caught.exception),
            "map test: text[0]: gate/canary/testdata/plan.golden is Python-owned; no Python test regenerates a file",
        )


# A Python rename commit that also moves gate/canary/c.py to gate/canary/d.py (the path forms).
C, D = "gate/canary/c.py", "gate/canary/d.py"
MOVED = "VALUE = 1\n"
REGISTRY = "gate/registry.json"
REGISTRY_BEFORE = '{"rows":[{"id":"moved","scope":["gate/canary/c.py"],"cap":1}]}\n'
REGISTRY_AFTER = '{"rows":[{"id":"moved","scope":["gate/canary/d.py"],"cap":1}]}\n'


def _moving_map(literals: tuple[tuple[str, int, str, str], ...] = ()) -> RenameMap:
    """_map's rename plus a files entry moving gate/canary/c.py to gate/canary/d.py."""
    data: dict[str, object] = {
        "schema": 1,
        "commit": "refactor: names",
        "py": [{"module": "gate.canary.a", "object": "first", "to": "third"}],
        "files": [{"from": C, "to": D}],
    }
    if literals:
        data["literals"] = [{"file": f, "line": n, "from": b, "to": a} for f, n, b, a in literals]
    return rename_map.load_map("test", json.dumps(data).encode())


class RuleJTest(unittest.TestCase):
    """Rule J through compare(): a law file is the before side with the path forms (and its edits) applied."""

    def test_rule_j_registry_scope_moved_by_path_forms_is_equal(self) -> None:
        before = {C: MOVED, REGISTRY: REGISTRY_BEFORE}
        after = {D: MOVED, REGISTRY: REGISTRY_AFTER}
        verdict = _compare(before, after, _moving_map())
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))
        self.assertEqual(verdict.renamed, 1)

    def test_rule_j_hand_edit_beyond_the_path_forms_differs(self) -> None:
        before = {C: MOVED, REGISTRY: REGISTRY_BEFORE}
        after = {D: MOVED, REGISTRY: REGISTRY_AFTER.replace('"cap":1', '"cap":2')}
        verdict = _compare(before, after, _moving_map())
        self.assertEqual(verdict.refused, ())
        self.assertEqual(verdict.differ, ("gate/registry.json: /rows/0/cap: 1 → 2, want 1",))


class OnePairListTest(unittest.TestCase):
    """The token rule's pairs are one list: a literal renaming a moved module's dotted part passes in a .py file (the
    string rule) and in a text file (rule T) alike."""

    def test_moved_module_part_literal_passes_in_py_and_text_files(self) -> None:
        use, plan = "gate/canary/use.py", "gate/canary/plan.yaml"
        literals = ((use, 1, '"c"', '"d"'), (plan, 1, '"c"', '"d"'))
        rmap = _moving_map(literals)
        before = {A: PAIR, C: MOVED, use: 'TARGET = "c"\n'}
        after = {A: RENAMED, D: MOVED, use: 'TARGET = "d"\n'}
        before_index, after_index = rename_scopes.index_modules(before), rename_scopes.index_modules(after)
        resolved, unresolved = rename_scopes.resolve_entries(before_index, rmap)
        self.assertEqual((unresolved, len(resolved)), ([], 1))
        got = rename_strings.string_refusals(before_index, after_index, rmap, resolved, before, after)
        self.assertEqual(got, [])
        self.assertEqual(rename_others.compare_rule_t(plan, 'module: "c"\n', 'module: "d"\n', rmap), ([], []))


# A .md the code reads is data; READER is the code file that names it.
TABLE = "docs/x/table.md"
READER = "gate/canary/reader.py"
TABLE_BEFORE = "| first | a |\n| S2-2 |\n"
TABLE_AFTER = "| third | a |\n| S2-9 |\n"
TABLE_LISTED = ((TABLE, 1, "first", "third"),)
TABLE_UNLISTED = f"{TABLE} changed and is neither compared nor listed"
TABLE_READ = f"read by the reviewers: {TABLE}"


def _table_verdict(
    readers: dict[str, str],
    literals: tuple[tuple[str, int, str, str], ...] = (),
    after: str = TABLE_AFTER,
) -> Verdict:
    """_compare() of a changed docs/x/table.md beside the given files, the same at both sides."""
    return _compare({**readers, TABLE: TABLE_BEFORE}, {**readers, TABLE: after}, _map(literals=literals))


class MarkdownReadByCodeTest(unittest.TestCase):
    """A changed .md whose repo path the before side's code holds in a string is judged by rule T; any other one is
    read by the reviewers."""

    def test_markdown_named_by_a_string_of_the_code_is_rule_t(self) -> None:
        readers = {
            "a Python string": {READER: 'TABLE = "docs/x/table.md"\n'},
            "a part of a Python string": {READER: 'TABLE = "see docs/x/table.md here"\n'},
            "an f-string's constant part": {READER: 'ROOT = "."\nTABLE = f"{ROOT}/docs/x/table.md"\n'},
            "a bytes string": {READER: 'TABLE = b"docs/x/table.md"\n'},
            "a string beside a docstring": {READER: '"""A reader."""\n\nTABLE = "docs/x/table.md"\n'},
            "a Go interpreted string": {"p/a.go": 'package p\n\nconst tablePath = "docs/x/table.md"\n'},
            "a Go raw string": {"p/a.go": "package p\n\nvar raw = `see\ndocs/x/table.md`\n"},
            "a JSON string value": {"gate/conf.json": '{"table": "docs/x/table.md"}\n'},
            "a part of a JSON string value": {"gate/conf.json": '{"rows": [["read docs/x/table.md here"]]}\n'},
            "a JSON value of a repeated key": {"gate/conf.json": '{"a": "docs/x/table.md", "a": 1}\n'},
            "an escaped JSON string value": {"gate/conf.json": '{"table": "docs\\/x\\/table.md"}\n'},
            "a JSON text of two values": {"gate/conf.json": '{"a": 1}\n{"table": "docs/x/table.md"}\n'},
            "a net's field": {"gate/nets.json": '{"nets": [\n{\n"id": "x",\n"file": "docs/x/table.md"\n}\n]}\n'},
        }
        for place, files in readers.items():
            with self.subTest(place):
                verdict = _table_verdict(files)
                self.assertEqual((verdict.refused, verdict.read), ((TABLE_UNLISTED,), ()))

    def test_markdown_the_code_reads_differs_beyond_its_literals(self) -> None:
        verdict = _table_verdict({READER: 'TABLE = "docs/x/table.md"\n'}, TABLE_LISTED)
        self.assertEqual((verdict.refused, verdict.read), ((), ()))
        self.assertEqual(verdict.differ, ("docs/x/table.md:2: differs from the before side with its literals applied",))

    def test_markdown_the_code_reads_renamed_by_its_literals_is_equal(self) -> None:
        after = TABLE_BEFORE.replace("first", "third")
        verdict = _table_verdict({READER: 'TABLE = "docs/x/table.md"\n'}, TABLE_LISTED, after)
        self.assertEqual((verdict.refused, verdict.differ, verdict.read), ((), (), ()))
        self.assertEqual(verdict.renamed, 1)

    def test_markdown_no_string_of_the_code_names_is_read_by_the_reviewers(self) -> None:
        in_map = '{"checked": ["docs/x/table.md"]}\n'
        readers = {
            "a Python comment": {READER: "VALUE = 1  # docs/x/table.md\n"},
            "a module docstring": {READER: '"""Reads docs/x/table.md."""\n\nVALUE = 1\n'},
            "a function docstring": {READER: 'def read():\n    """Reads docs/x/table.md."""\n    return 1\n'},
            "Go comments": {"p/a.go": "package p\n\n// docs/x/table.md\n/* docs/x/table.md */\nvar x = 1\n"},
            "a JSON key": {"gate/conf.json": '{"docs/x/table.md": 1}\n'},
            "a key of a JSON text of two values": {"gate/conf.json": '{"docs/x/table.md": 1}\n{"a": 1}\n'},
            "a rename map": {"docs/sprints/s1-1c-12-renames/TP-1.json": in_map},
            "the sidecar": {"docs/sprints/s1-1c-12-renames.json": in_map},
            "another kind of file": {"gate/canary/plan.yaml": 'table: "docs/x/table.md"\n'},
            "another path's string": {READER: 'OTHER = "docs/x/other.md"\n'},
            "nothing": {},
        }
        for place, files in readers.items():
            with self.subTest(place):
                verdict = _table_verdict(files)
                self.assertEqual((verdict.refused, verdict.differ, verdict.read), ((), (), (TABLE_READ,)))

    def test_markdown_spelled_with_an_escape_is_rule_t(self) -> None:
        readers = {
            "a Go hex escape": {"p/a.go": 'package p\n\nconst tablePath = "docs\\x2fx/table.md"\n'},
            "Go octal and unicode escapes": {"p/a.go": 'package p\n\nvar t = "docs\\057x/table\\u002emd"\n'},
            "a Python hex escape": {READER: 'TABLE = "docs\\x2fx/table.md"\n'},
            "Python unicode escapes": {READER: "TABLE = 'docs\\u002fx/table\\U0000002emd'\n"},
            "a Python character name": {READER: 'TABLE = "docs\\N{SOLIDUS}x/table.md"\n'},
            "Python octal escapes": {READER: 'TABLE = u"docs\\57x\\057table.md"\n'},
            "an escaped newline": {READER: 'TABLE = "docs/x/\\\ntable.md"\n'},
            "a bytes string": {READER: 'TABLE = b"docs\\x2fx/table.md"\n'},
            "an f-string": {READER: 'ROOT = "."\nTABLE = f"{ROOT}/docs\\x2fx/table.md"\n'},
            "an f-string's character name": {READER: 'TABLE = f"{A}\'\\"docs\\N{SOLIDUS}x/table.md"\n'},
            "an f-string holding a quote": {READER: "TABLE = f'{A}\"docs\\x2fx/table.md\"'\n"},
            "a string of an f-string's field": {READER: "TABLE = f\"{read('docs\\x2fx/table.md')}\"\n"},
            "a raw f-string in an f-string's field": {READER: "A = f\"{rf'docs\\x2fx/table.md'}\"\n"},
            "a string after a raw f-string": {READER: 'A = rf"{B}x" + f"docs\\x2fx/table.md"\n'},
        }
        for place, files in readers.items():
            with self.subTest(place):
                verdict = _table_verdict(files)
                self.assertEqual((verdict.refused, verdict.read), ((TABLE_UNLISTED,), ()))

    def test_markdown_whose_escape_the_code_does_not_decode_is_read_by_the_reviewers(self) -> None:
        readers = {
            "a Go raw string": {"p/a.go": "package p\n\nconst tablePath = `docs\\x2fx/table.md`\n"},
            "a Go comment": {"p/a.go": 'package p\n\n// "docs\\x2fx/table.md"\n'},
            "a Go escaped backslash": {"p/a.go": 'package p\n\nconst tablePath = "docs\\\\x2fx/table.md"\n'},
            "a Python raw string": {READER: 'TABLE = r"docs\\x2fx/table.md"\n'},
            "a Python raw bytes string": {READER: "TABLE = Rb'docs\\x2fx/table.md'\n"},
            "a Python raw f-string": {READER: 'TABLE = fR"{ROOT}/docs\\x2fx/table.md"\n'},
            "a Python escaped backslash": {READER: 'TABLE = "docs\\\\x2fx/table.md"\n'},
            "a Python docstring": {READER: '"""Reads docs\\x2fx/table.md."""\n\nVALUE = 1\n'},
            "a Python comment": {READER: 'VALUE = 1  # "docs\\x2fx/table.md"\n'},
        }
        for place, files in readers.items():
            with self.subTest(place):
                verdict = _table_verdict(files)
                self.assertEqual((verdict.refused, verdict.differ, verdict.read), ((), (), (TABLE_READ,)))

    def test_markdown_named_in_a_file_python_cannot_read_is_rule_t(self) -> None:
        for source in ("x = = 1  # docs/x/table.md\n", "x = 1  # docs/x/table.md\x00\n", "  x\n y # docs/x/table.md\n"):
            with self.subTest(source):
                before, after = {READER: source, TABLE: TABLE_BEFORE}, {READER: source, TABLE: TABLE_AFTER}
                got = rename_others.judge_other_files(
                    before, after, _map(), frozenset((TABLE,)), renamecheck.compare_mutant_sides
                )
                self.assertEqual((got.refused, got.read), ((TABLE_UNLISTED,), ()))

    def test_known_issues_row_changed_is_not_proved(self) -> None:
        issues = "docs/product/known-issues.md"
        reader = {"gate/runner/knownissues.py": f'TABLE = "{issues}"\n'}
        row = "| S2.2b-2 | S2.2b build |\n"
        before, after = {**reader, issues: row}, {**reader, issues: row.replace("S2.2b-2", "S2.2b-9")}
        verdict = _compare(before, after, _map())
        self.assertEqual(verdict.refused, (f"{issues} changed and is neither compared nor listed",))

    def test_markdown_read_by_an_unchanged_file_only_the_after_side_holds_is_rule_t(self) -> None:
        # the adapter's before side holds the .py files and the changed paths; an unchanged file's text is the same
        reader = {"p/a.go": 'package p\n\nconst tablePath = "docs/x/table.md"\n'}
        before = {A: PAIR, TABLE: TABLE_BEFORE}
        after = {A: RENAMED, TABLE: TABLE_AFTER, **reader}
        verdict = renamecheck.compare(before, after, _map(), frozenset((A, TABLE)))
        self.assertEqual((verdict.refused, verdict.read), ((TABLE_UNLISTED,), ()))

    def test_markdown_is_judged_by_the_before_side_of_a_changed_reader(self) -> None:
        reads, reads_not = 'TABLE = "docs/x/table.md"\n', "VALUE = 1\n"
        for old, new, refused, read in (
            (reads, reads_not, (TABLE_UNLISTED,), ()),
            (reads_not, reads, (), (TABLE_READ,)),
        ):
            with self.subTest(old):
                got = rename_others.judge_other_files(
                    {READER: old, TABLE: TABLE_BEFORE},
                    {READER: new, TABLE: TABLE_AFTER},
                    _map(),
                    frozenset((READER, TABLE)),
                    renamecheck.compare_mutant_sides,
                )
                self.assertEqual((got.refused, got.read), (refused, read))

    def test_deleted_markdown_the_code_reads_is_refused(self) -> None:
        reader = {READER: 'TABLE = "docs/x/table.md"\n'}
        verdict = _compare({**reader, TABLE: TABLE_BEFORE}, reader, _map())
        self.assertEqual(verdict.refused, (f"{TABLE} is added or deleted and no files or packages entry pairs it",))
        self.assertEqual(verdict.read, ())


class NotUTF8Test(unittest.TestCase):
    """The adapter decodes with replacement, so two different invalid byte strings can decode to one text: a changed
    non-.py path holding U+FFFD on a side is refused, never compared (fail closed)."""

    def test_invalid_bytes_changed_to_other_invalid_bytes_is_refused(self) -> None:
        blob = "gate/canary/blob.bin"
        before_text = b"\xff\x01".decode("utf-8", errors="replace")
        after_text = b"\xfe\x01".decode("utf-8", errors="replace")
        self.assertEqual(before_text, after_text)  # the lossy decoding this guards against
        rmap = _map()
        changed = frozenset((A, blob))
        verdict = renamecheck.compare({A: PAIR, blob: before_text}, {A: RENAMED, blob: after_text}, rmap, changed)
        self.assertEqual(
            verdict.refused,
            (
                "gate/canary/blob.bin: not UTF-8 at the before side; the proof cannot compare it",
                "gate/canary/blob.bin: not UTF-8 at the after side; the proof cannot compare it",
            ),
        )

    def test_utf8_text_change_is_compared(self) -> None:
        blob = "gate/canary/blob.txt"
        verdict = _compare({blob: "é\n"}, {blob: "è\n"}, _map())
        self.assertEqual(verdict.refused, ("gate/canary/blob.txt changed and is neither compared nor listed",))


class NewPackageTest(unittest.TestCase):
    """A package a rename starts brings an __init__.py of its own: one that holds no code pairs with no file."""

    def test_a_new_packages_empty_init_is_equal(self) -> None:
        for text in ("", '"""The package."""\n'):
            with self.subTest(text):
                got = _compare({}, {"gate/canary/new/__init__.py": text}, _map())
                self.assertEqual((got.refused, got.differ), ((), ()))

    def test_a_new_packages_init_with_code_is_refused(self) -> None:
        path = "gate/canary/new/__init__.py"
        unpaired = "is added or deleted and no files or packages entry pairs it"
        self.assertEqual(_compare({}, {path: "X = 1\n"}, _map()).refused, (f"{path} {unpaired}",))
        self.assertEqual(_compare({path: ""}, {}, _map()).refused, (f"{path} {unpaired}",))
        # a directory that held files is no new package, and one beside a module of its name takes its place
        held = {"gate/canary/new/b.py": "X = 1\n"}
        self.assertEqual(_compare(held, {**held, path: ""}, _map()).refused, (f"{path} {unpaired}",))
        module = {"gate/canary/new.py": "X = 1\n"}
        self.assertEqual(_compare(module, {**module, path: ""}, _map()).refused, (f"{path} {unpaired}",))
        other = "gate/canary/new/empty.py"
        self.assertEqual(_compare({}, {other: ""}, _map()).refused, (f"{other} {unpaired}",))


if __name__ == "__main__":
    unittest.main()
