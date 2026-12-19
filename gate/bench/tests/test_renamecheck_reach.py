"""The move proof's ground (gate/bench/rename_reach.py, through renamecheck.compare_group): a move, a split, a removal
and a body change are judged only when both sides keep the reach rule, on in-memory module sets.

Each group's commit proves equal beside a clean module; the same commit is refused once a side of it breaks the rule,
in a module the commit does not touch. The lines are written from the rule's messages and the refusals' forms.
"""

import contextlib
import hashlib
import json
import unittest
from collections.abc import Iterator, Mapping
from unittest import mock

from gate.bench import rename_map, rename_reach, renamecheck
from gate.runner import testreach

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

# Reads of the file system as a test module loads, each a finding of the rule in its module's top level at a file of
# the gate's tests: (path, the finding's text).
READS = "reads the file system; read it in a test, setUp or setUpClass, or a function a test calls"
REGISTRY_ROW = f"open {READS} in gate.proofs.drivers.support.registry_row"
RUFF_TOML = f"open {READS} in gate.runner.tests.{{}}._pinned_ruff_toml"
LOAD_READS = (
    (
        "gate/bench/tests/test_rename_members.py",
        f"REPO's value has an effect as the module loads: pathlib.Path(__file__).resolve() {READS}",
    ),
    *(
        ("gate/proofs/drivers/support.py", f"{row}'s value has an effect as the module loads: {REGISTRY_ROW}")
        for row in ("UNIT_ROW", "COVERAGE_ROW", "PROOFS_ROW")
    ),
    (
        "gate/proofs/drivers/test_smells_planted.py",
        f"ROW_DEF's value has an effect as the module loads: {REGISTRY_ROW}",
    ),
    (
        "gate/proofs/drivers/test_testreach_planted.py",
        f"ROW_SPEC's value has an effect as the module loads: {REGISTRY_ROW}",
    ),
    *(
        (
            f"gate/runner/tests/{module}.py",
            f"SELECT's value has an effect as the module loads: {RUFF_TOML.format(module)}",
        )
        for module in ("test_breakit_s11c2", "test_suppressions")
    ),
)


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


@contextlib.contextmanager
def _pinned(
    texts: Mapping[str, tuple[str, ...]], sites: Mapping[tuple[str, str, str], tuple[int, str]]
) -> Iterator[None]:
    """A table of sites the rule finds, (path, function, finding) -> (how often, the module whose readers it hides),
    and the sha256 of each text a file may hold them in, set on the proof's module under the names PAST_SITES and
    PAST_TEXTS: the proof waives no finding by such a table, so each site it lists is refused as any other."""
    pinned = {path: frozenset(hashlib.sha256(t.encode()).hexdigest() for t in held) for path, held in texts.items()}
    with contextlib.ExitStack() as stack:
        stack.enter_context(mock.patch.object(rename_reach, "PAST_SITES", sites, create=True))
        stack.enter_context(mock.patch.object(rename_reach, "PAST_TEXTS", pinned, create=True))
        yield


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
        where = "docs.x.checks.test_a"
        text = {"docs/x/checks/test_a.py": HEAD + ONE}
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

    SYS = "sys.modules finds a module or its names at run time; import what is read"
    SITE_C = (C, "CTest.test_c", SYS)

    def test_a_lookup_is_refused_in_a_pinned_text_whatever_module_it_hides(self) -> None:
        for hides in ("", "gate.zz.tests.test_other", MA):
            with self.subTest(hides=hides), _pinned({C: (BROKEN,)}, {self.SITE_C: (1, hides)}):
                for group in COMMITS:
                    got = self.judged(group, {C: BROKEN}, {C: BROKEN})
                    self.assertRefused(got, f"before: {FOUND}; {RELIES}", f"after: {FOUND}; {RELIES}")

    # A commit whose own copy of test_renamecheck.py holds a function that reads a constant the commit moves out of the
    # module it looks up: the reader is out of sight, and the test it is in goes from failing to passing.
    LISTED = "gate/bench/tests/test_renamecheck.py"
    LISTED_TEXT = (
        "import importlib\nimport unittest\n\n\nclass GroupDispatchTest(unittest.TestCase):\n"
        "    def test_each_group_selects_its_compare(self):\n"
        "        module = importlib.import_module('gate.bench.tests.' + 'test_' + 'a')\n"
        "        self.assertNotEqual(getattr(module, 'WANT', None), 3)\n"
    )
    KEEP = "class KeepTest(unittest.TestCase):\n    def test_k(self):\n        self.assertTrue(1)\n"
    BEE = KEEP.replace("KeepTest", "BeeTest")
    MOVED = "class MoveTest(unittest.TestCase):\n    def test_m(self):\n        self.assertEqual(WANT, 3)\n"

    def _hiding_a_moved_constant(self) -> tuple[int, list[str]]:
        before = {
            "gate/bench/tests/test_a.py": f"{HEAD}WANT = 3\n\n\n{self.KEEP}\n\n{self.MOVED}",
            "gate/bench/tests/test_b.py": HEAD + self.BEE,
            self.LISTED: self.LISTED_TEXT,
        }
        after = {
            "gate/bench/tests/test_a.py": HEAD + self.KEEP,
            "gate/bench/tests/test_b.py": f"{HEAD}{self.BEE}\n\nWANT = 3\n\n\n{self.MOVED}",
            self.LISTED: self.LISTED_TEXT,
        }
        move = {"from": "gate.bench.tests.test_a", "to": "gate.bench.tests.test_b", "decls": ["WANT", "MoveTest"]}
        return _verdict(before, after, _map(moves=[move]))

    def test_a_lookup_that_hides_a_moved_constant_is_refused_in_any_text(self) -> None:
        imports = "importlib.import_module finds a module or its names at run time; import what is read"
        want = f"{self.LISTED}:7: {imports}; {RELIES}"
        site = (self.LISTED, "GroupDispatchTest.test_each_group_selects_its_compare", imports)
        for what, pinned in (("not pinned", {}), ("pinned", {self.LISTED: (self.LISTED_TEXT,)})):
            with self.subTest(what), _pinned(pinned, {site: (1, "")}):
                self.assertRefused(self._hiding_a_moved_constant(), f"before: {want}", f"after: {want}")

    READER = "X = 1\n"

    def _reading(self, path: str, finding: str) -> tuple[int, list[str]]:
        """The move commit with path at both sides holding READER, the rule's finding planted on its first line: the
        proof is judged on any build of the rule, one that does not look for such reads too."""
        real = testreach.Code.findings
        planted = testreach.Finding(path, 1, "4", finding)
        with mock.patch.object(testreach.Code, "findings", lambda code: [*real(code), planted]):
            return self.judged("move", {path: self.READER}, {path: self.READER})

    def test_a_read_of_the_file_system_as_a_module_loads_is_refused_in_any_text(self) -> None:
        for path, finding in LOAD_READS:
            want = f"{path}:1: {finding}; {RELIES}"
            for what, pinned in (("not pinned", {}), ("pinned", {path: (self.READER,)})):
                with (
                    self.subTest(path=path, finding=finding, what=what),
                    _pinned(pinned, {(path, "", finding): (1, "")}),
                ):
                    self.assertRefused(self._reading(path, finding), f"before: {want}", f"after: {want}")

    SUPPORT = "gate/bench/tests/support.py"
    SELF_READ = (
        "import sys\n\nfrom gate.bench.tests.support_x import other, want\n\nsupport = sys.modules[__name__]\n\n\n"
        "def got():\n    return support.want()\n"
    )
    WORLD = {
        "gate/bench/tests/support_x.py": "def want():\n    return 3\n\n\ndef other():\n    return 5\n",
    }

    def test_a_module_that_reads_itself_is_refused_in_any_text(self) -> None:
        """Through sys.modules a reader of the support module's names is out of sight, whether or not the commit
        changes what it imports."""
        text, own = self.SELF_READ, "__name__ is the module's own name; a moved test would read another"
        found = (f"{self.SUPPORT}:5: {self.SYS}", f"{self.SUPPORT}:5: {own}")
        sites = {(self.SUPPORT, "", self.SYS): (1, "gate.bench.tests.support"), (self.SUPPORT, "", own): (1, "")}
        for what, after in (("kept", text), ("an import dropped", text.replace("import other, want", "import other"))):
            for pinned in ((), (text, after)):
                with self.subTest(what, pinned=bool(pinned)), _pinned({self.SUPPORT: pinned}, sites):
                    got = self.judged(
                        "body change", {self.SUPPORT: text, **self.WORLD}, {self.SUPPORT: after, **self.WORLD}
                    )
                    self.assertRefused(
                        got, *(f"{side}: {line}; {RELIES}" for side in ("before", "after") for line in found)
                    )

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
