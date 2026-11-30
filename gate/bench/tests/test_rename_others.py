"""The Python rename proof's other changed files (S1.1c-12 design note v4 §2.9's table and rule T, §3.8): each path
git diff names judged by one rule, through compare(); the expected lines are §2.9's and tools/astequal/others.go's
texts, with no prefix (the command line adds "renamecheck: ")."""

import json
import unittest

from gate.bench import renamecheck
from gate.bench.renamecheck import RenameMap, Verdict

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
    return renamecheck.load_map("test", json.dumps(data).encode())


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
    """Every other changed path is judged by exactly one row of §2.9's table."""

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

    def test_nets_file_refused_until_built(self) -> None:
        paths = ("gate/law.json", "gate/nets.json", "gate/registry.json", "tools/importcheck/rules.json")
        verdict = _compare({p: "[1]\n" for p in paths}, {p: "[2]\n" for p in paths}, _map())
        self.assertEqual(
            verdict.refused,
            (
                "gate/law.json: rule J is not built yet; the proof cannot judge this file",
                "gate/nets.json: rule N is not built yet; the proof cannot judge this file",
                "gate/registry.json: rule J is not built yet; the proof cannot judge this file",
                "tools/importcheck/rules.json: rule J is not built yet; the proof cannot judge this file",
            ),
        )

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

    def test_deleted_path_is_refused(self) -> None:
        verdict = _compare({"docs/notes.txt": "first\n"}, {}, _map())
        self.assertEqual(
            verdict.refused, ("docs/notes.txt is added or deleted and no files or packages entry pairs it",)
        )

    def test_text_entry_for_python_owned_file_is_refused(self) -> None:
        with self.assertRaises(renamecheck.MapError) as caught:
            _map(text=("gate/canary/testdata/plan.golden",))
        self.assertEqual(
            str(caught.exception),
            "map test: text[0]: gate/canary/testdata/plan.golden is Python-owned; no Python test regenerates a file",
        )


if __name__ == "__main__":
    unittest.main()
