"""The move proof's ground (gate/bench/rename_reach.py, through renamecheck.compare_group): a move, a split, a removal
and a body change are judged only when both sides keep the reach rule, on in-memory module sets.

Each group's commit proves equal beside a clean module; the same commit is refused once a side of it breaks the rule,
in a module the commit does not touch. The lines are written from the rule's messages and the refusals' forms.
"""

import json
import unittest
from unittest import mock

from gate.bench import rename_map, rename_reach, renamecheck

A = "gate/zz/tests/test_a.py"
B = "gate/zz/tests/test_b.py"
S = "gate/zz/tests/support_a.py"
C = "gate/zz/tests/test_c.py"
MA, MB, MS = "gate.zz.tests.test_a", "gate.zz.tests.test_b", "gate.zz.tests.support_a"
PLANT = "docs/sprints/s1-1c-13-plants/TR-1.json"
HEAD = "import unittest\n\n\n"
ONE = "class OneTest(unittest.TestCase):\n    def test_one(self):\n        self.assertEqual(1, 1)\n"
TWO = "class TwoTest(unittest.TestCase):\n    def test_two(self):\n        self.assertTrue(2)\n"
BASE = "class Base(unittest.TestCase):\n    def check(self):\n        self.assertTrue(3)\n"
TEST = "    def test_base(self):\n        self.check()\n"
CLEAN = HEAD + "class CTest(unittest.TestCase):\n    def test_c(self):\n        self.assertTrue(4)\n"
BROKEN = "import sys\n" + CLEAN.replace("self.assertTrue(4)", 'self.assertTrue(sys.modules["x"])')
RELIES = "the proof relies on the testreach rule"
FOUND = f"{C}:7: sys.modules finds a module or its names at run time; import what is read"


def _map(**keys: object) -> rename_map.RenameMap:
    data = {"schema": 2, "commit": "test: a commit", **keys}
    return rename_map.load_map("test", json.dumps(data).encode())


def _entry(test_id: str, **keys: object) -> dict[str, object]:
    return {"id": test_id, "proof": {"plants": [PLANT]}, **keys}


# The group -> (its before side, its after side, its map's entries).
COMMITS = {
    "move": (
        {A: HEAD + ONE + "\n\n" + TWO, B: HEAD + BASE},
        {A: HEAD + ONE, B: HEAD + BASE + "\n\n" + TWO},
        {"moves": [{"from": MA, "to": MB, "decls": ["TwoTest"]}]},
    ),
    "split": (
        {A: HEAD + ONE + "\n\n" + BASE + "\n" + TEST},
        {
            A: HEAD.rstrip("\n")
            + f"\n\nfrom gate.zz.tests import support_a\n\n\n{ONE}\n\nclass Base(support_a.Base):\n{TEST}",
            S: HEAD + BASE,
        },
        {
            "moves": [
                {
                    "from": MA,
                    "to": MS,
                    "decls": [],
                    "copies": [{"from": f"{MA}:Base", "to": f"{MS}:Base"}],
                    "split": ["Base"],
                }
            ]
        },
    ),
    "removal": (
        {A: HEAD + ONE + "\n\n" + TWO},
        {A: HEAD + ONE},
        {"removed": [_entry(f"py:{MA}.TwoTest.test_two", what="test")]},
    ),
    "body change": (
        {A: HEAD + ONE},
        {A: HEAD + ONE.replace("assertEqual(1, 1)", "assertEqual(2, 2)")},
        {"changed": [_entry(f"py:{MA}.OneTest.test_one", finding="G8-1")]},
    ),
}


def _verdict(before: dict[str, str], after: dict[str, str], rmap: rename_map.RenameMap) -> tuple[int, list[str]]:
    changed = frozenset(p for p in before.keys() | after.keys() if before.get(p) != after.get(p))
    return renamecheck.verdict_lines(renamecheck.compare_group(before, after, rmap, changed))


class GroundTest(unittest.TestCase):
    maxDiff = None

    def judged(self, group: str, at_before: dict[str, str], at_after: dict[str, str]) -> tuple[int, list[str]]:
        """The group's commit with more files at each side."""
        before, after, keys = COMMITS[group]
        rmap = _map(**keys)
        self.assertEqual(rename_map.map_group(rmap), group)
        return _verdict({**before, **at_before}, {**after, **at_after}, rmap)

    def assertRefused(self, got: tuple[int, list[str]], *lines: str) -> None:
        self.assertEqual(got, (2, [f"renamecheck: {line}" for line in (*lines, "refused")]))

    def test_each_groups_commit_is_equal_beside_a_clean_module(self) -> None:
        for group in COMMITS:
            with self.subTest(group=group):
                code, lines = self.judged(group, {C: CLEAN}, {C: CLEAN})
                self.assertEqual(code, 0, lines)

    def test_a_before_side_that_breaks_the_rule_is_refused(self) -> None:
        for group in COMMITS:
            with self.subTest(group=group):
                self.assertRefused(self.judged(group, {C: BROKEN}, {C: CLEAN}), f"before: {FOUND}; {RELIES}")

    def test_an_after_side_that_breaks_the_rule_is_refused(self) -> None:
        for group in COMMITS:
            with self.subTest(group=group):
                self.assertRefused(self.judged(group, {C: CLEAN}, {C: BROKEN}), f"after: {FOUND}; {RELIES}")

    def test_both_sides_are_named(self) -> None:
        got = self.judged("move", {C: BROKEN}, {C: BROKEN})
        self.assertRefused(got, f"before: {FOUND}; {RELIES}", f"after: {FOUND}; {RELIES}")

    def test_a_side_that_does_not_parse_is_refused(self) -> None:
        got = self.judged("move", {C: CLEAN}, {C: "def f(:\n"})
        self.assertRefused(got, f"after: {C}:1: does not parse: invalid syntax")

    SHIM = "gate/runner/pyshim.py"
    RUN = "def run(loader, name):\n    return loader.loadTestsFromName(name)\n"
    SITE = f"{SHIM}::run loadTestsFromName"

    def test_a_listed_site_is_accepted(self) -> None:
        for group in COMMITS:
            with self.subTest(group=group):
                code, lines = self.judged(group, {self.SHIM: self.RUN}, {self.SHIM: self.RUN})
                self.assertEqual(code, 0, lines)
        other = self.RUN.replace("def run", "def load")
        want = "loadTestsFromName finds a module or its names at run time; import what is read"
        got = self.judged("move", {self.SHIM: other}, {self.SHIM: other})
        self.assertRefused(got, *(f"{side}: {self.SHIM}:2: {want}; {RELIES}" for side in ("before", "after")))

    def test_a_listed_function_that_changes_is_refused(self) -> None:
        changed = self.RUN.replace("return ", "name = name.strip()\n    return ")
        for group in COMMITS:
            for what, after in (("edited", {self.SHIM: changed}), ("gone", {self.SHIM: "X = 1\n"})):
                with self.subTest(group=group, what=what):
                    got = self.judged(group, {self.SHIM: self.RUN}, after)
                    self.assertRefused(got, f"{self.SITE} is an exception of testreach and changes")

    def test_a_listed_function_whose_comment_changes_is_accepted(self) -> None:
        commented = self.RUN.replace("return ", "# unittest's own loading\n    return ")
        code, lines = self.judged("removal", {self.SHIM: self.RUN}, {self.SHIM: self.RUN})
        self.assertEqual(code, 0, lines)
        ground = rename_reach.Ground({self.SHIM: self.RUN}, {self.SHIM: commented})
        self.assertEqual(ground.refusals(_map(**COMMITS["move"][2]), frozenset()), [])

    def test_the_list_is_the_proofs_own_never_a_sides(self) -> None:
        listed = {
            "tools/allowlists/testreach.json": json.dumps({"entries": [{"target": f"{C}::CTest.test_c sys.modules"}]})
        }
        got = self.judged("move", {C: BROKEN, **listed}, {C: BROKEN, **listed})
        self.assertRefused(got, f"before: {FOUND}; {RELIES}", f"after: {FOUND}; {RELIES}")

    def test_a_map_naming_a_module_outside_the_scope_is_refused(self) -> None:
        where = "docs.language.checks.test_semantics"
        text = {"docs/language/checks/test_semantics.py": HEAD + ONE}
        want = f"{where} is no test code the testreach rule judges; {RELIES}"
        self.assertRefused(
            _verdict(text, {B: HEAD + ONE}, _map(moves=[{"from": where, "to": MB, "decls": ["OneTest"]}])),
            f"moves[0]: {want}",
        )
        self.assertRefused(
            _verdict(text, {}, _map(removed=[_entry(f"py:{where}.OneTest.test_one", what="test")])),
            f"removed[0]: {want}",
        )
        self.assertRefused(
            _verdict(text, text, _map(changed=[_entry(f"py:{where}.OneTest.test_one", finding="G8-1")])),
            f"changed[0]: {want}",
        )

    def test_a_reader_outside_the_scope_is_refused(self) -> None:
        """A file the rule does not judge, a fixture among them, may not import test code: its reads are unseen."""
        want = f"imports the test code {MA} from outside the testreach rule's scope"
        for path in ("docs/x/read.py", "tools/read.py", "gate/zz/testdata/read.py"):
            for statement in (f"from {MA} import OneTest", f"import {MA}", "from gate.zz.tests import test_a as t"):
                with self.subTest(path=path, statement=statement):
                    reader = {path: f"import os\n{statement}\n"}
                    found = [f"{side}: {path}:2: {want}; {RELIES}" for side in ("before", "after")]
                    self.assertRefused(self.judged("move", reader, reader), *found)
            other = {path: "import os\nfrom gate.zz import work\nTEXT = 'from gate.zz.tests import test_a'\n"}
            code, lines = self.judged("move", other, other)
            self.assertEqual(code, 0, lines)
        broken = {"docs/x/read.py": f"import {MA}\ndef f(:\n"}
        found = [f"{side}: docs/x/read.py names test code and does not parse; {RELIES}" for side in ("before", "after")]
        self.assertRefused(self.judged("move", broken, broken), *found)

    def test_a_past_site_is_accepted_at_a_side(self) -> None:
        text = "sys.modules finds a module or its names at run time; import what is read"
        for hides in ("", "gate.zz.tests.test_other"):
            with self.subTest(hides=hides), mock.patch.object(rename_reach, "PAST_SITES", {(C, text): hides}):
                for group in COMMITS:
                    code, lines = self.judged(group, {C: BROKEN}, {C: BROKEN})
                    self.assertEqual(code, 0, lines)

    def test_a_past_site_that_hides_a_changed_modules_readers_is_refused(self) -> None:
        text = "sys.modules finds a module or its names at run time; import what is read"
        with mock.patch.object(rename_reach, "PAST_SITES", {(C, text): MA}):
            for group in ("move", "removal", "body change"):
                with self.subTest(group=group):
                    want = f"before: {C}:7 hides who reads {MA}, and this commit takes names out of it; {RELIES}"
                    self.assertRefused(self.judged(group, {C: BROKEN}, {C: BROKEN}), want)
            code, lines = self.judged("split", {C: BROKEN}, {C: BROKEN})
            self.assertEqual(code, 0, lines)  # the split class keeps its name
            before, _, _ = COMMITS["move"]
            copied = {S: HEAD + ONE}
            copy = [{"from": f"{MA}:OneTest", "to": f"{MS}:OneTest"}]
            rmap = _map(moves=[{"from": MA, "to": MS, "decls": [], "copies": copy}])
            code, lines = _verdict({**before, C: BROKEN}, {**before, **copied, C: BROKEN}, rmap)
            self.assertEqual(code, 0, lines)  # a copy takes nothing out

    def test_the_rename_group_is_judged_as_before(self) -> None:
        """A rename has its own lookup rules, pinned by the replay of the schema-1 maps."""
        rmap = _map(py=[{"module": MA, "object": "helper", "to": "check"}])
        before = {A: "def helper():\n    return 1\n", C: BROKEN}
        after = {A: "def check():\n    return 1\n", C: BROKEN}
        with mock.patch.object(rename_reach, "Ground") as ground:
            code, lines = _verdict(before, after, rmap)
        self.assertEqual(code, 0, lines)
        ground.assert_not_called()


if __name__ == "__main__":
    unittest.main()
