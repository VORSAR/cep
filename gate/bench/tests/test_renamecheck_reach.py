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

# The reads of the file system as a test module loads that the sprint's commits hold, each a finding of the rule
# in its module's top level: (path, the finding's text).
READS = "reads the file system; read it in a test, setUp or setUpClass, or a function a test calls"
REGISTRY_ROW = f"open {READS} in gate.proofs.drivers.support.registry_row"
RUFF_TOML = f"open {READS} in gate.runner.tests.{{}}._pinned_ruff_toml"
PAST_READS = (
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
def _past(
    texts: Mapping[str, tuple[str, ...]], sites: Mapping[tuple[str, str, str], tuple[int, str]] | None = None
) -> Iterator[None]:
    """The proof's past sites as sites (its own table when None), each file's past texts those of texts."""
    pinned = {path: frozenset(hashlib.sha256(t.encode()).hexdigest() for t in held) for path, held in texts.items()}
    with contextlib.ExitStack() as stack:
        if sites is not None:
            stack.enter_context(mock.patch.object(rename_reach, "PAST_SITES", sites))
        stack.enter_context(mock.patch.object(rename_reach, "PAST_TEXTS", pinned))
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

    def test_a_past_site_is_accepted_at_both_sides(self) -> None:
        for hides in ("", "gate.zz.tests.test_other"):
            with self.subTest(hides=hides), _past({C: (BROKEN,)}, {self.SITE_C: (1, hides)}):
                for group in COMMITS:
                    code, lines = self.judged(group, {C: BROKEN}, {C: BROKEN})
                    self.assertEqual(code, 0, lines)

    def test_a_past_site_the_after_side_alone_has_stands_only_in_a_past_text(self) -> None:
        """The table is for commits older than the rule, and a past text of a file is one of those commits' sides: a
        commit may bring such a lookup into its file or change its function only as one of them had the file."""
        more = BROKEN + "        self.assertTrue(5)\n"
        rmap = _map(**COMMITS["move"][2])
        for what, before in (("added", CLEAN), ("its function changed", more)):
            with self.subTest(what=what):
                ground = rename_reach.Ground({C: before}, {C: BROKEN})
                with _past({C: (BROKEN, more)}, {self.SITE_C: (1, "")}):
                    self.assertEqual(ground.refusals(rmap, frozenset({C})), [])
                with _past({C: (more,)}, {self.SITE_C: (1, "")}):
                    self.assertEqual(ground.refusals(rmap, frozenset({C})), [f"after: {FOUND}; {RELIES}"])

    # A commit that moves a class holding a past site from test_c.py to test_d.py, which holds no such site before it.
    D, MD, MC = "gate/zz/tests/test_d.py", "gate.zz.tests.test_d", "gate.zz.tests.test_c"
    LOOKS = 'class CTest(unittest.TestCase):\n    def test_c(self):\n        self.assertTrue(sys.modules["x"])\n'
    NEW = 'class DTest(unittest.TestCase):\n    def test_d(self):\n        self.assertTrue(sys.modules["y"])\n'
    MOVED_FROM = f"import sys\n{HEAD}{LOOKS}\n\n{TWO}"
    MOVED_TO = f"import sys\n{HEAD}{ONE}\n\n{LOOKS}"

    def _moving_a_past_site(self, to: str, pinned: tuple[str, ...]) -> tuple[int, list[str]]:
        """The move with test_d.py's after side to, its past texts pinned, test_c.py's before side its one."""
        before = {C: self.MOVED_FROM, self.D: HEAD + ONE}
        after = {C: HEAD + TWO, self.D: to}
        listed = {(path, "CTest.test_c", self.SYS): (1, "") for path in (C, self.D)}
        move = {"from": self.MC, "to": self.MD, "decls": ["CTest"]}
        with _past({C: (self.MOVED_FROM,), self.D: pinned}, listed):
            return _verdict(before, after, _map(moves=[move]))

    def test_a_past_site_a_move_carries_to_a_past_text_of_another_file_is_accepted(self) -> None:
        code, lines = self._moving_a_past_site(self.MOVED_TO, (self.MOVED_TO,))
        self.assertEqual(code, 0, lines)

    def test_a_new_lookup_beside_a_moved_past_site_is_refused(self) -> None:
        """Even in a text taken for a past one: the table lists the moved function alone."""
        more = f"{self.MOVED_TO}\n\n{self.NEW}"
        want = f"after: {self.D}:17: {self.SYS}; {RELIES}"
        self.assertRefused(self._moving_a_past_site(more, (more,)), want)

    def test_a_moved_past_site_in_a_text_its_new_file_never_had_is_refused(self) -> None:
        want = f"after: {self.D}:12: {self.SYS}; {RELIES}"
        self.assertRefused(self._moving_a_past_site(self.MOVED_TO, (HEAD + ONE,)), want)

    def test_a_past_site_is_one_functions_and_as_often_as_listed(self) -> None:
        twice = BROKEN + '        self.assertTrue(sys.modules["y"])\n'
        other = BROKEN.replace("test_c", "test_d")
        again = f"{C}:8: {self.SYS}"
        with _past({C: (twice, other)}, {self.SITE_C: (1, "")}):
            for what, text, found in (("twice", twice, (FOUND, again)), ("another function", other, (FOUND,))):
                with self.subTest(what):
                    got = self.judged("move", {C: text}, {C: text})
                    sides = ("before", "after")
                    self.assertRefused(got, *(f"{side}: {line}; {RELIES}" for side in sides for line in found))

    def test_a_new_lookup_in_a_file_with_past_sites_is_refused(self) -> None:
        """The proof's own table, not a test's: a file it names is open to the sites it names alone."""
        imports = "importlib.import_module finds a module or its names at run time; import what is read"
        for path, head, body, line, finding in (
            (
                "gate/bench/tests/test_renamecheck.py",
                "import importlib\n",
                'self.assertTrue(importlib.import_module("gate.bench.tests." + "test_" + "a"))',
                7,
                imports,
            ),
            ("gate/bench/tests/support.py", "import sys\n", 'self.assertTrue(sys.modules["x"])', 7, self.SYS),
        ):
            clean = head + CLEAN
            broken = clean.replace("self.assertTrue(4)", body)
            want = f"{path}:{line}: {finding}; {RELIES}"
            with self.subTest(path=path, what="added"):
                self.assertRefused(self.judged("body change", {path: clean}, {path: broken}), f"after: {want}")
            with self.subTest(path=path, what="at both sides"):
                got = self.judged("body change", {path: broken}, {path: broken})
                self.assertRefused(got, f"before: {want}", f"after: {want}")

    def test_a_past_site_that_hides_a_changed_modules_readers_is_refused(self) -> None:
        """What a module had may not change while a reader of it is out of sight; what is added has no reader yet."""
        with _past({C: (BROKEN,)}, {self.SITE_C: (1, MA)}):
            for group in COMMITS:
                with self.subTest(group=group):
                    want = f"before: {C}:7 hides who reads {MA}, which this commit changes; {RELIES}"
                    self.assertRefused(self.judged(group, {C: BROKEN}, {C: BROKEN}), want)
            before, _, _ = COMMITS["move"]
            added = {A: HEAD + ONE + "\n\n" + TWO + "\n\n" + TWO.replace("TwoTest", "MoreTest")}
            rmap = _map(changed=[_entry(f"py:{MA}.MoreTest.test_two", finding="G8-1")])
            code, lines = _verdict({**before, C: BROKEN}, {**before, **added, C: BROKEN}, rmap)
            self.assertEqual(code, 0, lines)

    # A commit whose own copy of test_renamecheck.py holds the listed function, which reads a constant the commit moves
    # out of the module it looks up: the reader is out of sight, and the test it is in goes from failing to passing.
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

    def test_a_past_site_in_a_text_its_file_never_had_is_refused(self) -> None:
        """The table lists a function by its name, so a commit could write any body under it; a past site stands only
        in its file as the commits older than the rule had it."""
        imports = "importlib.import_module finds a module or its names at run time; import what is read"
        want = f"{self.LISTED}:7: {imports}; {RELIES}"
        self.assertRefused(self._hiding_a_moved_constant(), f"before: {want}", f"after: {want}")

    def test_a_past_site_in_a_past_text_is_accepted(self) -> None:
        """The witness that the text alone decides: the same commit, its file's text taken for a past one."""
        with _past({self.LISTED: (self.LISTED_TEXT,)}):
            code, lines = self._hiding_a_moved_constant()
        self.assertEqual(code, 0, lines)

    def test_each_file_of_a_past_site_has_its_past_texts(self) -> None:
        files = {path for path, _, _ in rename_reach.PAST_SITES}
        self.assertEqual(set(rename_reach.PAST_TEXTS), files)
        for path in sorted(files):
            with self.subTest(path=path):
                held = rename_reach.PAST_TEXTS[path]
                self.assertTrue(held)
                self.assertTrue(all(len(digest) == 64 and int(digest, 16) >= 0 for digest in held))

    READER = "X = 1\n"

    def _reading(self, path: str, finding: str) -> tuple[int, list[str]]:
        """The move commit with path at both sides holding READER, the rule's finding planted on its first line: the
        table is judged on any build of the rule, one that does not look for such reads too."""
        real = testreach.Code.findings
        planted = testreach.Finding(path, 1, "4", finding)
        with mock.patch.object(testreach.Code, "findings", lambda code: [*real(code), planted]):
            return self.judged("move", {path: self.READER}, {path: self.READER})

    def test_a_past_read_of_the_file_system_in_a_past_text_is_accepted(self) -> None:
        for path, finding in PAST_READS:
            with self.subTest(path=path, finding=finding), _past({path: (self.READER,)}):
                code, lines = self._reading(path, finding)
                self.assertEqual(code, 0, lines)

    def test_a_past_read_of_the_file_system_in_another_text_is_refused(self) -> None:
        for path, finding in PAST_READS:
            with self.subTest(path=path, finding=finding):
                want = f"{path}:1: {finding}; {RELIES}"
                self.assertRefused(self._reading(path, finding), f"before: {want}", f"after: {want}")

    SUPPORT = "gate/bench/tests/support.py"
    SELF_READ = (
        "import sys\n\nfrom gate.bench.tests.support_x import other, want\n\nsupport = sys.modules[__name__]\n\n\n"
        "def got():\n    return support.want()\n"
    )
    WORLD = {
        "gate/bench/tests/support_x.py": "def want():\n    return 3\n\n\ndef other():\n    return 5\n",
        "gate/bench/tests/support_y.py": "def want():\n    return 4\n",
    }

    def test_an_import_a_hidden_reader_may_read_is_held_as_it_was(self) -> None:
        """The support module reads its own names through sys.modules, its imported ones too."""
        text, drop = self.SELF_READ, "import other, want"
        from_y = "\nfrom gate.bench.tests.support_y import want\n"
        for what, after in (
            ("dropped", text.replace(drop, "import other")),
            ("re-pointed", text.replace(drop, "import other").replace("\n\nsupport", from_y + "\nsupport", 1)),
            ("bound again by an import", text.replace("\n\nsupport", from_y + "\nsupport", 1)),
            ("bound again by a def", text + "\n\ndef want():\n    return 4\n"),
        ):
            with self.subTest(what), _past({self.SUPPORT: (text, after)}):
                got = self.judged(
                    "body change", {self.SUPPORT: text, **self.WORLD}, {self.SUPPORT: after, **self.WORLD}
                )
                where = f"before: {self.SUPPORT}:5 hides who reads gate.bench.tests.support, which this commit changes"
                self.assertRefused(got, f"{where}; {RELIES}")

    def test_a_move_into_a_module_that_reads_itself_is_equal(self) -> None:
        """What a module gains has no reader yet, an import it gains for it too."""
        head = "import unittest\n\nfrom os import sep\n\n\n"
        helper = "def joined(case):\n    case.assertEqual(sep, sep)\n"
        before = {A: f"{head}{helper}\n\n{ONE}", self.SUPPORT: self.SELF_READ, **self.WORLD}
        after = self.SELF_READ.replace("import sys\n", "import sys\nfrom os import sep\n") + "\n\n" + helper
        copies = [{"from": f"{MA}:joined", "to": "gate.bench.tests.support:joined"}]
        rmap = _map(moves=[{"from": MA, "to": "gate.bench.tests.support", "decls": [], "copies": copies}])
        with _past({self.SUPPORT: (self.SELF_READ, after)}):
            code, lines = _verdict(before, {**before, self.SUPPORT: after}, rmap)
        self.assertEqual(code, 0, lines)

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
