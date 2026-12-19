"""testlist: the Go and Python test ids of two revisions compared."""

import contextlib
import dataclasses
import faulthandler
import io
import json
import os
import signal
import subprocess
import sys
import tempfile
import unittest
from collections.abc import Mapping
from unittest import mock

from gate import wait
from gate.bench import rename_map, testlist
from gate.bench.tests.support import GIT_ENV, REPO, alive, git_env
from gate.runner import workers

CAP_S = 300.0  # two cold `go test -list` builds of a two-package module, two worktrees, one Python listing each

BEFORE = ["go:example.com/a.TestA", "go:example.com/a.TestB", "py:gate.x.tests.test_x.X.test_one"]


class Core(unittest.TestCase):
    def test_equal_lists_exit_0(self):
        removed, added = testlist.diff_ids(BEFORE, list(reversed(BEFORE)))
        self.assertEqual((removed, added), ([], []))
        self.assertEqual(
            testlist.comparison_verdict(removed, added, 2, 1), (0, ["testlist: 2 Go and 1 Python tests equal"])
        )

    def test_renamed_test_is_named(self):
        after = ["go:example.com/a.TestA", "go:example.com/a.TestRenamed", "py:gate.x.tests.test_x.X.test_one"]
        removed, added = testlist.diff_ids(BEFORE, after)
        self.assertEqual((removed, added), (["go:example.com/a.TestB"], ["go:example.com/a.TestRenamed"]))
        self.assertEqual(
            testlist.comparison_verdict(removed, added, 2, 1),
            (1, ["testlist: - go:example.com/a.TestB", "testlist: + go:example.com/a.TestRenamed"]),
        )

    def test_added_test_is_named(self):
        after = [*BEFORE, "py:gate.x.tests.test_x.X.test_two", "go:example.com/a.TestC"]
        removed, added = testlist.diff_ids(BEFORE, after)
        self.assertEqual((removed, added), ([], ["go:example.com/a.TestC", "py:gate.x.tests.test_x.X.test_two"]))
        self.assertEqual(
            testlist.comparison_verdict(removed, added, 3, 2),
            (1, ["testlist: + go:example.com/a.TestC", "testlist: + py:gate.x.tests.test_x.X.test_two"]),
        )

    def test_removed_test_is_named(self):
        removed, added = testlist.diff_ids(BEFORE, ["go:example.com/a.TestB"])
        self.assertEqual((removed, added), (["go:example.com/a.TestA", "py:gate.x.tests.test_x.X.test_one"], []))
        self.assertEqual(
            testlist.comparison_verdict(removed, added, 1, 0),
            (1, ["testlist: - go:example.com/a.TestA", "testlist: - py:gate.x.tests.test_x.X.test_one"]),
        )

    def test_a_doubled_id_is_a_difference(self):
        # A test module that imports another's TestCase lists its ids twice; one fewer copy runs it once fewer.
        removed, added = testlist.diff_ids([*BEFORE, BEFORE[2]], BEFORE)
        self.assertEqual((removed, added), ([BEFORE[2]], []))


class GoList(unittest.TestCase):
    def test_names_belong_to_the_next_ok_line(self):
        text = (
            "TestB\nTestA\nExampleC\n"
            "ok  \texample.com/a\t0.012s\n"
            "?   \texample.com/b\t[no test files]\n"
            "FuzzD\n"
            "ok  \texample.com/c\t(cached)\n"
        )
        self.assertEqual(
            testlist.parse_go_list(text),
            ["go:example.com/a.TestB", "go:example.com/a.TestA", "go:example.com/a.ExampleC", "go:example.com/c.FuzzD"],
        )

    def test_unparsable_line_is_refused(self):
        with self.assertRaisesRegex(testlist.Failure, r"unparsable line 2: 'FAIL\\texample.com/a \[build failed\]'"):
            testlist.parse_go_list("TestA\nFAIL\texample.com/a [build failed]\n")

    def test_names_with_no_ok_line_are_refused(self):
        with self.assertRaisesRegex(testlist.Failure, r"TestA has no ok line"):
            testlist.parse_go_list("ok  \texample.com/a\t0.1s\nTestA\n")

    def test_names_before_a_no_test_files_line_are_refused(self):
        with self.assertRaisesRegex(testlist.Failure, r"line 2: TestA before a package with no test files"):
            testlist.parse_go_list("TestA\n?   \texample.com/b\t[no test files]\n")


MODULE = "module example.com/t\n\ngo 1.22\n"
PROOFS = "module example.com/t/gate/proofs\n\ngo 1.22\n"
A_TEST = 'package a\n\nimport "testing"\n\nfunc TestA(t *testing.T) {}\n\nfunc TestB(t *testing.T) {}\n'
P_TEST = 'package p\n\nimport "testing"\n\nfunc TestP(t *testing.T) {}\n'
PY_TEST = "import unittest\n\n\nclass X(unittest.TestCase):\n    def test_one(self):\n        pass\n"


class Adapter(unittest.TestCase):
    def setUp(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo = os.path.join(tmp.name, "repo")
        self.env = git_env()
        files = {
            "go.mod": MODULE,
            "a/a.go": "package a\n",
            "a/a_test.go": A_TEST,
            "gate/proofs/go.mod": PROOFS,
            "gate/proofs/p/p_test.go": P_TEST,
            "gate/__init__.py": "",
            "gate/x/__init__.py": "",
            "gate/x/tests/__init__.py": "",
            "gate/x/tests/test_x.py": PY_TEST,
        }
        for name, text in files.items():
            self.write(name, text)
        self.git("init", "-q", "-b", "main")
        self.commit("good")
        self.good = self.git("rev-parse", "HEAD").strip()

    def write(self, name: str, text: str) -> None:
        path = os.path.join(self.repo, name)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)

    def git(self, *argv: str) -> str:
        with tempfile.TemporaryFile() as out:
            subprocess.run(
                ["git", *argv], cwd=self.repo, env=self.env, stdin=subprocess.DEVNULL, stdout=out, check=True
            )
            out.seek(0)
            return out.read().decode("utf-8", errors="replace")

    def commit(self, message: str) -> None:
        self.git("add", "-A")
        self.git("-c", "core.hooksPath=/dev/null", "commit", "-q", "-m", message)

    def run_testlist(self, *revs: str) -> tuple[int, str]:
        script = os.path.join(REPO, "gate", "bench", "testlist.py")
        with tempfile.TemporaryFile() as out:
            code = subprocess.run(
                [sys.executable, "-I", "-B", script, *revs],
                cwd=self.repo,
                env=self.env,
                stdin=subprocess.DEVNULL,
                stdout=out,
                stderr=subprocess.STDOUT,
                timeout=CAP_S,
            ).returncode
            out.seek(0)
            return code, out.read().decode("utf-8", errors="replace")

    def test_equal_revisions_list_both_languages(self):
        # The positive witness for the refusal below: the same module lists every id at a building revision.
        self.assertEqual(self.run_testlist(self.good, self.good), (0, "testlist: 3 Go and 1 Python tests equal\n"))

    def test_package_that_does_not_build_exits_2(self):
        self.write("a/a.go", 'package a\n\nfunc broken() int { return "no" }\n')
        self.commit("broken")
        code, out = self.run_testlist(self.good, "HEAD")
        self.assertEqual(code, 2, out)
        self.assertRegex(out, r"^testlist: go test -list at HEAD: exit 1\b")
        self.assertEqual(self.git("worktree", "list", "--porcelain").count("worktree "), 1)  # none left behind


if __name__ == "__main__":
    unittest.main()


class OuterRepositoryTest(unittest.TestCase):
    """A test's git commands run in its own temporary repo; GIT_DIR or GIT_INDEX_FILE inherited from a hook, a rebase
    or a shell must not point them at another repository."""

    def test_an_inherited_git_dir_is_never_written(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            sentinel = os.path.join(tmp, "sentinel")
            clean = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")} | GIT_ENV
            subprocess.run(["git", "init", "-q", "-b", "main", sentinel], env=clean, check=True)
            outer = {
                "GIT_DIR": os.path.join(sentinel, ".git"),
                "GIT_INDEX_FILE": os.path.join(sentinel, ".git", "index"),
            }
            with mock.patch.dict(os.environ, outer):
                case = Adapter("test_equal_revisions_list_both_languages")
                try:
                    case.setUp()
                except subprocess.CalledProcessError:
                    pass
                finally:
                    case.doCleanups()
            log = subprocess.run(
                ["git", "-C", sentinel, "log", "--all", "--oneline"], env=clean, capture_output=True, text=True
            )
            self.assertEqual(log.stdout, "")
            status = subprocess.run(
                ["git", "-C", sentinel, "status", "--porcelain"], env=clean, capture_output=True, text=True
            )
            self.assertEqual(status.stdout, "")


CEP = "github.com/vorsar/cep"
RT = f"go:{CEP}/internal/runtime"
NULLS, ORDERING = f"go:{CEP}/internal/expr.TestCompareNulls", f"go:{CEP}/internal/expr.TestCompareNullsOrdering"
PLANTS = {"plants": ["docs/sprints/s1-1c-13-plants/G5-7.json"]}
VULNS = "py:gate.runner.tests.test_vulns_row"


def _map(**lists: object) -> rename_map.RenameMap:
    data = json.dumps({"schema": 2, "commit": "test(x): one change"} | lists).encode()
    return rename_map.load_map("m.json", data)


def _go(pkg: str, obj: str, to: str) -> dict[str, str]:
    return {"pkg": f"{CEP}/{pkg}", "object": obj, "to": to}


def _removed(tid: str) -> dict[str, object]:
    return {"id": tid, "what": "test", "proof": {"covered": "unchanged"}}


def _changed(tid: str, into: list[str] | None = None) -> dict[str, object]:
    return {"id": tid, "finding": "G8-41", "proof": PLANTS} | ({"into": into} if into else {})


def _compare(maps: list[rename_map.RenameMap], before: list[str], after: list[str]) -> tuple[int, list[str]]:
    idmap = testlist.id_map_of([(f"m{i}.json", m) for i, m in enumerate(maps)], before, before_rev="B")
    removed, added = testlist.compare_ids(before, after, idmap)
    return testlist.mapped_verdict(removed, added, testlist.successor_findings(after, idmap))


LOAD, BOMB = "gate.bench.tests.test_load", "EntriesReadUnderADecompressionBomb"


def _py(obj: str, to: str) -> dict[str, str]:
    return {"module": LOAD, "object": obj, "to": to}


def _refusal(maps: list[rename_map.RenameMap], before: list[str]) -> str:
    try:
        testlist.id_map_of([(f"m{i}.json", m) for i, m in enumerate(maps)], before, before_rev="B")
    except testlist.Failure as e:
        return str(e)
    return "no refusal"


class CanonicalId(unittest.TestCase):
    def test_canonical_id_keeps_an_import_path_id(self) -> None:
        for tid in (f"{RT}.TestX", f"go:{CEP}.TestX", f"go:{CEP}/gate/proofs/drivers.TestY", "py:a.B.test_c"):
            with self.subTest(tid=tid):
                self.assertEqual(testlist.canonical_id(tid), tid)

    def test_canonical_id_refuses_a_directory_id(self) -> None:
        for tid in ("go:internal/runtime.TestX", f"{RT}.TestX/sub", f"{RT}.helper", "py:a.test_b", "TestX"):
            with self.subTest(tid=tid), self.assertRaises(testlist.Failure) as caught:
                testlist.canonical_id(tid)
            self.assertEqual(str(caught.exception), f"not a test id: {tid}")


class IdMapCompare(unittest.TestCase):
    def test_renamed_test_with_its_pair_mapped_is_equal(self) -> None:
        m = _map(go=[_go("internal/runtime_test", "TestOld", "TestNew")])
        self.assertEqual(_compare([m], [f"{RT}.TestOld", f"{RT}.TestA"], [f"{RT}.TestA", f"{RT}.TestNew"])[0], 0)

    def test_renamed_test_without_its_pair_names_both_ids(self) -> None:
        m = _map(go=[_go("internal/runtime", "TestA", "TestB")])
        before, after = [f"{RT}.TestA", f"{RT}.TestOld"], [f"{RT}.TestB", f"{RT}.TestNew"]
        self.assertEqual(_compare([m], before, after), (1, [f"testlist: - {RT}.TestOld", f"testlist: + {RT}.TestNew"]))

    def test_two_old_ids_onto_one_new_id_are_refused(self) -> None:
        m = _map(go=[_go("internal/runtime", "TestA", "TestC"), _go("internal/runtime_test", "TestB", "TestC")])
        want = f"map m0.json: {RT}.TestA and {RT}.TestB both map onto {RT}.TestC"
        self.assertEqual(_refusal([m], [f"{RT}.TestA", f"{RT}.TestB"]), want)
        onto_present = _map(go=[_go("internal/runtime", "TestA", "TestB")])
        want = f"map m0.json: {RT}.TestA and {RT}.TestB both map onto {RT}.TestB"
        self.assertEqual(_refusal([onto_present], [f"{RT}.TestA", f"{RT}.TestB"]), want)

    def test_mapped_old_id_absent_before_is_refused(self) -> None:
        m = _map(go=[_go("internal/runtime", "TestGone", "TestNew")])
        self.assertEqual(_refusal([m], [f"{RT}.TestA"]), f"map m0.json: {RT}.TestGone is not a test at B")
        removal = _map(removed=[{"id": f"{RT}.TestGone", "what": "test", "proof": {"covered": "unchanged"}}])
        self.assertEqual(_refusal([removal], [f"{RT}.TestA"]), f"map m0.json: {RT}.TestGone is not a test at B")

    def test_test_added_in_a_rename_commit_is_named(self) -> None:
        m = _map(go=[_go("internal/runtime", "TestOld", "TestNew")])
        self.assertEqual(
            _compare([m], [f"{RT}.TestOld"], [f"{RT}.TestNew", f"{RT}.TestExtra"]), (1, [f"testlist: + {RT}.TestExtra"])
        )

    def test_go_test_moved_by_a_moves_entry_maps_its_package(self) -> None:
        move = {"from": ".", "to": "conformance/scenario", "decls": ["cep_test.TestTwo", "cep_test.fcHelper"]}
        before, after = (
            [f"go:{CEP}.TestTwo", f"go:{CEP}.TestOne"],
            [f"go:{CEP}.TestOne", f"go:{CEP}/conformance/scenario.TestTwo"],
        )
        self.assertEqual(_compare([_map(moves=[move])], before, after)[0], 0)

    def test_go_test_moved_without_its_entry_is_named(self) -> None:
        before, after = [f"go:{CEP}.TestTwo"], [f"go:{CEP}/conformance/scenario.TestTwo"]
        self.assertEqual(
            _compare([], before, after),
            (1, [f"testlist: - go:{CEP}.TestTwo", f"testlist: + go:{CEP}/conformance/scenario.TestTwo"]),
        )

    def test_python_module_moved_maps_every_id_under_it(self) -> None:
        m = _map(files=[{"from": "gate/a/tests/test_x.py", "to": "gate/b/tests/test_x.py"}])
        before = [
            "py:gate.a.tests.test_x.X.test_one",
            "py:gate.a.tests.test_x.Y.test_two",
            "py:gate.a.tests.test_xy.X.test_one",
        ]
        after = [
            "py:gate.b.tests.test_x.X.test_one",
            "py:gate.b.tests.test_x.Y.test_two",
            "py:gate.a.tests.test_xy.X.test_one",
        ]
        self.assertEqual(_compare([m], before, after)[0], 0)

    def test_renamed_class_holding_tests_maps_its_ids_and_keeps_its_borrowers(self) -> None:
        m = _map(py=[{"module": "gate.runner.tests.test_vulns_row", "object": "Scan", "to": "ScanWorld"}])
        before = [f"{VULNS}.Scan.test_a", f"{VULNS}.Exempt.test_a", f"{VULNS}.Scanner.test_b"]
        after = [f"{VULNS}.ScanWorld.test_a", f"{VULNS}.Exempt.test_a", f"{VULNS}.Scanner.test_b"]
        self.assertEqual(_compare([m], before, after)[0], 0)
        method = _map(py=[{"module": "gate.runner.tests.test_vulns_row", "object": "Scan.test_a", "to": "test_all"}])
        self.assertEqual(_compare([method], before[:1], [f"{VULNS}.Scan.test_all"])[0], 0)

    def test_removed_inherited_run_with_its_entry_is_equal(self) -> None:
        split = {
            "from": "gate.runner.tests.test_vulns_row",
            "to": "gate.runner.tests.support_vulns",
            "decls": [],
            "copies": [{"from": "gate.runner.tests.test_vulns_row:Scan", "to": "gate.runner.tests.support_vulns:Scan"}],
            "split": ["Scan"],
        }
        removed = {"id": f"{VULNS}.Exempt.test_a_scan", "what": "inherited-run", "proof": PLANTS}
        m = _map(moves=[split], removed=[removed])
        before, after = [f"{VULNS}.Exempt.test_a_scan", f"{VULNS}.Exempt.test_b"], [f"{VULNS}.Exempt.test_b"]
        self.assertEqual(_compare([m], before, after)[0], 0)

    def test_removed_inherited_run_without_its_entry_is_named(self) -> None:
        before, after = [f"{VULNS}.Exempt.test_a_scan", f"{VULNS}.Exempt.test_b"], [f"{VULNS}.Exempt.test_b"]
        self.assertEqual(_compare([], before, after), (1, [f"testlist: - {VULNS}.Exempt.test_a_scan"]))

    def test_split_listed_with_into_is_equal(self) -> None:
        m = _map(changed=[_changed(NULLS, [NULLS, ORDERING]), _changed(ORDERING)])
        self.assertEqual(_compare([m], [NULLS], [NULLS, ORDERING])[0], 0)

    def test_split_without_a_changed_entry_is_named(self) -> None:
        self.assertEqual(_compare([], [NULLS], [NULLS, ORDERING]), (1, [f"testlist: + {ORDERING}"]))

    def test_changed_and_renamed_id_is_refused(self) -> None:
        g = rename_map.GoRename(
            f"{CEP}/internal/expr", "TestCompareNulls", rename_map.parse_object_path("TestCompareNulls"), "TestNulls"
        )
        c = rename_map.Change(NULLS, "G8-41", rename_map.Proof(("plants",), ("p.json",)))
        m = rename_map.RenameMap(schema=2, commit="x", go=(g,), changed=(c,))
        want = f"map m0.json: {NULLS} is changed and renamed; a body change is its own commit"
        self.assertEqual(_refusal([m], [NULLS]), want)
        r = rename_map.Removal(NULLS, "test", rename_map.Proof(("covered",), covered="unchanged"))
        renamed_removed = rename_map.RenameMap(schema=2, commit="x", go=(g,), removed=(r,))
        self.assertEqual(_refusal([renamed_removed], [NULLS]), f"map m0.json: {NULLS} is renamed and removed")

    def test_split_old_id_present_after_without_into_keeping_it_is_named(self) -> None:
        a1, a2 = f"{RT}.TestA1", f"{RT}.TestA2"
        m = _map(changed=[_changed(f"{RT}.TestA", [a1, a2]), _changed(a1), _changed(a2)])
        self.assertEqual(
            _compare([m], [f"{RT}.TestA"], [f"{RT}.TestA", a1, a2]),
            (1, [f"testlist: changed {RT}.TestA is still present; into does not keep it"]),
        )

    def test_split_successor_missing_after_is_named(self) -> None:
        a1, a2 = f"{RT}.TestA1", f"{RT}.TestA2"
        m = _map(changed=[_changed(f"{RT}.TestA", [a1, a2]), _changed(a1), _changed(a2)])
        self.assertEqual(
            _compare([m], [f"{RT}.TestA"], [a1]), (1, [f"testlist: changed {RT}.TestA: successor {a2} is missing"])
        )
        kept = _map(changed=[_changed(NULLS)])
        self.assertEqual(_compare([kept], [NULLS], []), (1, [f"testlist: changed {NULLS} is missing"]))

    def test_into_naming_an_id_the_map_does_not_list_is_refused(self) -> None:
        c = rename_map.Change(NULLS, "G8-41", rename_map.Proof(("plants",), ("p.json",)), (NULLS, ORDERING))
        m = rename_map.RenameMap(schema=2, commit="x", changed=(c,))
        want = f"map m0.json: changed {NULLS}: into {ORDERING} is not a changed entry of this map"
        self.assertEqual(_refusal([m], [NULLS]), want)

    def test_merge_of_two_tests_into_one_is_equal(self) -> None:
        a, b = f"{RT}.TestA", f"{RT}.TestB"
        m = _map(changed=[_changed(a), _changed(b, [a])])
        self.assertEqual(_compare([m], [a, b], [a])[0], 0)

    def test_new_test_listed_in_changed_is_equal(self) -> None:
        new = f"{RT}.TestNew"
        self.assertEqual(_compare([_map(changed=[_changed(new)])], [f"{RT}.TestA"], [f"{RT}.TestA", new])[0], 0)

    def test_test_move_maps_each_moved_class_ids(self) -> None:
        move = {
            "from": "gate.runner.tests.test_gomods",
            "to": "gate.runner.tests.test_deps",
            "decls": ["BuiltMark", "helper"],
        }
        before = ["py:gate.runner.tests.test_gomods.BuiltMark.test_a", "py:gate.runner.tests.test_gomods.Other.test_b"]
        after = ["py:gate.runner.tests.test_deps.BuiltMark.test_a", "py:gate.runner.tests.test_gomods.Other.test_b"]
        self.assertEqual(_compare([_map(moves=[move])], before, after)[0], 0)

    def test_maps_compose_in_the_order_given(self) -> None:
        first, second = (
            _map(go=[_go("internal/runtime", "TestA", "TestB")]),
            _map(go=[_go("internal/runtime", "TestB", "TestC")]),
        )
        idmap = testlist.id_map_of([("1.json", first), ("2.json", second)], [f"{RT}.TestA"], before_rev="B")
        self.assertEqual(dict(idmap.renamed), {f"{RT}.TestA": f"{RT}.TestC"})
        self.assertEqual(_compare([first, second], [f"{RT}.TestA"], [f"{RT}.TestC"])[0], 0)

    def test_literals_with_test_ids_hold_their_contents(self) -> None:
        literal = {
            "file": "internal/runtime/drain_test.go",
            "line": 60,
            "from": '"G2-98: the barrier"',
            "to": '"the barrier"',
            "test": [f"{RT}.TestDrain"],
        }
        idmap = testlist.id_map_of([("m.json", _map(literals=[literal]))], [f"{RT}.TestDrain"], before_rev="B")
        self.assertEqual(dict(idmap.literals), {f"{RT}.TestDrain": (("G2-98: the barrier", "the barrier"),)})

    def test_package_move_maps_every_test_under_its_import_path(self) -> None:
        m = _map(packages=[{"from": "internal/io", "to": "internal/cepio"}])
        before = [f"go:{CEP}/internal/io.TestA", f"go:{CEP}/internal/io/sub.TestB", f"go:{CEP}/internal/iox.TestC"]
        after = [f"go:{CEP}/internal/cepio.TestA", f"go:{CEP}/internal/cepio/sub.TestB", f"go:{CEP}/internal/iox.TestC"]
        self.assertEqual(_compare([m], before, after)[0], 0)
        self.assertEqual(
            _compare([m], before, before),
            (
                1,
                [
                    f"testlist: - go:{CEP}/internal/cepio.TestA",
                    f"testlist: - go:{CEP}/internal/cepio/sub.TestB",
                    f"testlist: + go:{CEP}/internal/io.TestA",
                    f"testlist: + go:{CEP}/internal/io/sub.TestB",
                ],
            ),
        )

    def test_reshapes_change_no_id(self) -> None:
        reshape = {"dir": "internal/event", "from": ["a_test.go"], "to": ["b_test.go"]}
        idmap = testlist.id_map_of(
            [("m.json", _map(reshapes=[reshape]))], [f"go:{CEP}/internal/event.TestX"], before_rev="B"
        )
        self.assertEqual((dict(idmap.renamed), dict(idmap.removed), idmap.changed), ({}, {}, frozenset()))

    def test_class_and_method_renamed_in_one_map_compose(self) -> None:
        m = _map(py=[_py("BreakIt2", BOMB), _py("BreakIt2.test_entries_of", "test_entries_of_a_bomb")])
        before = [f"py:{LOAD}.BreakIt2.test_entries_of", f"py:{LOAD}.BreakIt2.test_other"]
        after = [f"py:{LOAD}.{BOMB}.test_entries_of_a_bomb", f"py:{LOAD}.{BOMB}.test_other"]
        self.assertEqual(_compare([m], before, after), (0, ["testlist: 0 Go and 0 Python tests equal"]))

    def test_method_entry_before_its_class_entry_composes_the_same(self) -> None:
        m = _map(py=[_py("BreakIt2.test_entries_of", "test_entries_of_a_bomb"), _py("BreakIt2", BOMB)])
        before = [f"py:{LOAD}.BreakIt2.test_entries_of", f"py:{LOAD}.BreakIt2.test_other"]
        after = [f"py:{LOAD}.{BOMB}.test_entries_of_a_bomb", f"py:{LOAD}.{BOMB}.test_other"]
        self.assertEqual(_compare([m], before, after), (0, ["testlist: 0 Go and 0 Python tests equal"]))

    def test_method_renamed_with_its_class_unrenamed_keeps_the_class(self) -> None:
        m = _map(py=[_py("BreakIt2.test_entries_of", "test_entries_of_a_bomb")])
        own = f"py:{LOAD}.Other.test_entries_of"  # its own method of the same name: not renamed
        idmap = testlist.id_map_of([("m.json", m)], [f"py:{LOAD}.BreakIt2.test_entries_of", own], before_rev="B")
        self.assertEqual(
            dict(idmap.renamed),
            {f"py:{LOAD}.BreakIt2.test_entries_of": f"py:{LOAD}.BreakIt2.test_entries_of_a_bomb"},
        )

    def test_inherited_run_follows_its_base_methods_rename_under_its_own_class(self) -> None:
        base, sub, own = (f"py:{LOAD}.{c}.test_entries_of" for c in ("BreakIt2", "Sub", "Other"))
        far = "py:gate.bench.tests.test_far.Far.test_entries_of"  # a subclass in another module
        inherits = {sub: base, far: base}
        before = [base, sub, own, far, f"py:{LOAD}.Sub.test_other"]
        method = _py("BreakIt2.test_entries_of", "test_entries_of_a_bomb")
        idmap = testlist.id_map_of([("m.json", _map(py=[method]))], before, before_rev="B", inherits=inherits)
        self.assertEqual(
            dict(idmap.renamed),
            {
                base: f"py:{LOAD}.BreakIt2.test_entries_of_a_bomb",
                sub: f"py:{LOAD}.Sub.test_entries_of_a_bomb",
                far: "py:gate.bench.tests.test_far.Far.test_entries_of_a_bomb",
            },
        )
        both = _map(py=[_py("BreakIt2", BOMB), method])
        idmap = testlist.id_map_of([("m.json", both)], before, before_rev="B", inherits=inherits)
        self.assertEqual(idmap.renamed[base], f"py:{LOAD}.{BOMB}.test_entries_of_a_bomb")
        self.assertEqual(idmap.renamed[sub], f"py:{LOAD}.Sub.test_entries_of_a_bomb")
        later = _map(py=[_py(f"{BOMB}.test_entries_of", "test_entries_of_a_bomb")])
        maps = [("1.json", _map(py=[_py("BreakIt2", BOMB)])), ("2.json", later)]
        idmap = testlist.id_map_of(maps, before, before_rev="B", inherits=inherits)
        self.assertEqual(idmap.renamed[sub], f"py:{LOAD}.Sub.test_entries_of_a_bomb")
        self.assertNotIn(own, idmap.renamed)


class CommandLine(unittest.TestCase):
    def test_maps_and_flags_are_read_in_order(self) -> None:
        self.assertEqual(testlist.parse_args(["a", "b"]), ("a", "b", [], True, None))
        self.assertEqual(
            testlist.parse_args(["a", "--map", "x.json", "b", "--no-subtests", "--map", "y.json"]),
            ("a", "b", ["x.json", "y.json"], False, None),
        )
        self.assertEqual(testlist.parse_args(["a", "--jobs", "4", "b"]), ("a", "b", [], True, 4))
        self.assertEqual(testlist.parse_args(["a", "b", "--jobs", "1"]), ("a", "b", [], True, 1))
        for argv in (
            ["a"],
            ["a", "b", "c"],
            ["a", "b", "--map"],
            ["a", "b", "--subtests"],
            ["a", "b", "--jobs"],
            ["a", "b", "--jobs", "0"],
            ["a", "b", "--jobs", "-2"],
            ["a", "b", "--jobs", "two"],
            ["a", "b", "--jobs", "04"],
            ["a", "b", "--jobs", "513"],
        ):
            with self.subTest(argv=argv), self.assertRaises(testlist.Failure) as caught:
                testlist.parse_args(argv)
            self.assertEqual(str(caught.exception), testlist.USAGE)

    def test_a_map_that_cannot_be_read_exits_2(self) -> None:
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = testlist.main(["no-such-rev-a", "no-such-rev-b", "--map", "x.json"])
        self.assertEqual(code, 2)
        self.assertTrue(
            out.getvalue().startswith("testlist: map x.json: git show at no-such-rev-b: exit "), out.getvalue()
        )


GT = f"go:{CEP}/internal/parser"


def _subtests(maps: list[rename_map.RenameMap], before: list[tuple[str, str]], after: list[tuple[str, str]]):
    ids = sorted({t for t, _ in before})
    idmap = testlist.id_map_of([(f"m{i}.json", m) for i, m in enumerate(maps)], ids, before_rev="B")
    return testlist.subtest_lines(before, after, idmap)


def _literal(tests: list[str], old: str = '"old case"', new: str = '"new case"') -> dict[str, object]:
    return {"file": "internal/parser/fragment_test.go", "line": 9, "from": old, "to": new, "test": tests}


class Subtests(unittest.TestCase):
    def test_go_run_events_are_the_elements(self) -> None:
        events = "\n".join(
            json.dumps(e)
            for e in (
                {"Action": "start", "Package": f"{CEP}/internal/parser"},
                {"Action": "run", "Package": f"{CEP}/internal/parser", "Test": "TestX"},
                {"Action": "run", "Package": f"{CEP}/internal/parser", "Test": "TestX/a_b"},
                {"Action": "run", "Package": f"{CEP}/internal/parser", "Test": "TestX/a_b/deeper#01"},
                {"Action": "output", "Package": f"{CEP}/internal/parser", "Test": "TestX", "Output": "x\n"},
                {"Action": "pass", "Package": f"{CEP}/internal/parser", "Test": "TestX"},
                {"Action": "skip", "Package": f"{CEP}/internal/parser", "Test": "TestY"},
            )
        )
        elements, failed = testlist.go_run_elements("build note\n" + events + "\n")
        self.assertEqual(elements, [(f"{GT}.TestX", ""), (f"{GT}.TestX", "a_b"), (f"{GT}.TestX", "a_b/deeper#01")])
        self.assertEqual(failed, [f"{GT}.TestY"])

    def test_python_sub_path_is_the_subtest_ids_tail(self) -> None:
        tid = "gate.x.tests.test_x.X.test_a"
        for tail in ("[case a] (n=1)", "[msg]", "(n=1)", "(<subtest>)"):
            with self.subTest(tail=tail):
                self.assertEqual(testlist.py_sub_path(tid, f"{tid} {tail}"), tail)
        with self.assertRaises(testlist.Failure):
            testlist.py_sub_path(tid, "gate.x.tests.test_x.X.test_b [msg]")

    def test_k3s_literal_renames_one_subtest_is_equal(self) -> None:
        m = _map(literals=[_literal([f"{GT}.TestX"])])
        before = [(f"{GT}.TestX", ""), (f"{GT}.TestX", "old_case"), (f"{GT}.TestX", "kept")]
        after = [(f"{GT}.TestX", ""), (f"{GT}.TestX", "new_case"), (f"{GT}.TestX", "kept")]
        self.assertEqual(_subtests([m], before, after), ([], []))

    def test_same_literal_changed_in_a_second_test_is_named(self) -> None:
        m = _map(literals=[_literal([f"{GT}.TestX"])])
        before = [(f"{GT}.TestX", "old_case"), (f"{GT}.TestY", "old_case")]
        after = [(f"{GT}.TestX", "new_case"), (f"{GT}.TestY", "new_case")]
        self.assertEqual(
            _subtests([m], before, after),
            ([f"testlist: - {GT}.TestY/old_case", f"testlist: + {GT}.TestY/new_case"], []),
        )

    def test_k3s_literal_in_a_package_level_table_maps_each_test_that_runs_it(self) -> None:
        m = _map(literals=[_literal([f"{GT}.TestX", f"{GT}.TestY"])])
        before = [(f"{GT}.TestX", "old_case"), (f"{GT}.TestY", "old_case")]
        after = [(f"{GT}.TestX", "new_case"), (f"{GT}.TestY", "new_case")]
        self.assertEqual(_subtests([m], before, after), ([], []))

    def test_moved_table_test_running_one_subtest_fewer_is_named(self) -> None:
        m = _map(moves=[{"from": ".", "to": "conformance/scenario", "decls": ["cep_test.TestT"]}])
        moved = f"go:{CEP}/conformance/scenario.TestT"
        before = [(f"go:{CEP}.TestT", ""), (f"go:{CEP}.TestT", "a"), (f"go:{CEP}.TestT", "b")]
        self.assertEqual(
            _subtests([m], before, [(moved, ""), (moved, "a")]),
            ([f"testlist: - go:{CEP}.TestT/b (the map makes it {moved}/b)"], []),
        )

    def test_moved_table_test_with_the_same_subtests_is_equal(self) -> None:
        m = _map(moves=[{"from": ".", "to": "conformance/scenario", "decls": ["cep_test.TestT"]}])
        moved = f"go:{CEP}/conformance/scenario.TestT"
        before = [(f"go:{CEP}.TestT", ""), (f"go:{CEP}.TestT", "a"), (f"go:{CEP}.TestT", "b")]
        self.assertEqual(_subtests([m], before, [(moved, ""), (moved, "a"), (moved, "b")]), ([], []))

    def test_body_change_dropping_a_table_case_prints_the_lost_subtest(self) -> None:
        m = _map(changed=[_changed(f"{GT}.TestX")])
        before = [(f"{GT}.TestX", ""), (f"{GT}.TestX", "case_1"), (f"{GT}.TestX", "case_2")]
        after = [(f"{GT}.TestX", ""), (f"{GT}.TestX", "case_1")]
        self.assertEqual(_subtests([m], before, after), ([], [f"testlist: lost {GT}.TestX/case_2"]))

    def test_body_change_keeping_every_case_prints_nothing_lost(self) -> None:
        m = _map(changed=[_changed(f"{GT}.TestX")])
        before = [(f"{GT}.TestX", ""), (f"{GT}.TestX", "case_1"), (f"{GT}.TestX", "case_2")]
        self.assertEqual(_subtests([m], before, list(reversed(before))), ([], []))

    def test_split_group_compares_its_old_tests_with_its_successors(self) -> None:
        a1, a2 = f"{GT}.TestA1", f"{GT}.TestA2"
        m = _map(changed=[_changed(f"{GT}.TestA", [a1, a2]), _changed(a1), _changed(a2)])
        before = [(f"{GT}.TestA", "x"), (f"{GT}.TestA", "y"), (f"{GT}.TestA", "z")]
        after = [(a1, "x"), (a2, "y"), (a2, "w")]
        self.assertEqual(
            _subtests([m], before, after),
            ([], [f"testlist: lost {GT}.TestA/z", f"testlist: gained {a2}/w"]),
        )

    def test_go_subtest_names_follow_go_rewrite_and_ordinals(self) -> None:
        m = _map(literals=[_literal([f"{GT}.TestX"], '"a b"', '"c d"')])
        before = [(f"{GT}.TestX", "a_b"), (f"{GT}.TestX", "a_b#01"), (f"{GT}.TestX", "a_b/a_b")]
        after = [(f"{GT}.TestX", "c_d"), (f"{GT}.TestX", "c_d#01"), (f"{GT}.TestX", "c_d/c_d")]
        self.assertEqual(_subtests([m], before, after), ([], []))

    def test_go_subtest_literal_holding_a_slash_maps_every_level_it_spans(self) -> None:
        m = _map(literals=[_literal([f"{GT}.TestX"], '"case35/pre-epoch day"', '"pre-epoch/one day before"')])
        before = [
            (f"{GT}.TestX", "case35/pre-epoch_day"),
            (f"{GT}.TestX", "case35/pre-epoch_day#01"),
            (f"{GT}.TestX", "outer/case35/pre-epoch_day"),
        ]
        after = [
            (f"{GT}.TestX", "pre-epoch/one_day_before"),
            (f"{GT}.TestX", "pre-epoch/one_day_before#01"),
            (f"{GT}.TestX", "outer/pre-epoch/one_day_before"),
        ]
        self.assertEqual(_subtests([m], before, after), ([], []))

    def test_go_subtest_literal_holding_a_slash_leaves_a_partial_match_alone(self) -> None:
        m = _map(literals=[_literal([f"{GT}.TestX"], '"a/b"', '"c/d"')])
        before = [(f"{GT}.TestX", "a"), (f"{GT}.TestX", "a/bc"), (f"{GT}.TestX", "b")]
        self.assertEqual(_subtests([m], before, before), ([], []))

    def test_go_subtest_takes_the_literal_that_spans_the_most_levels_in_either_order(self) -> None:
        before = [(f"{GT}.TestX", "a"), (f"{GT}.TestX", "a/b"), (f"{GT}.TestX", "a/c"), (f"{GT}.TestX", "a/b#01")]
        after = [(f"{GT}.TestX", "x"), (f"{GT}.TestX", "y"), (f"{GT}.TestX", "x/c"), (f"{GT}.TestX", "y#01")]
        short, long = _literal([f"{GT}.TestX"], '"a"', '"x"'), _literal([f"{GT}.TestX"], '"a/b"', '"y"')
        for name, literals in (("the short one first", [short, long]), ("the long one first", [long, short])):
            with self.subTest(name):
                self.assertEqual(_subtests([_map(literals=literals)], before, after), ([], []))

    def test_python_subtest_takes_each_literal_once_in_either_order(self) -> None:
        py = "py:gate.x.tests.test_x.X.test_a"

        def literal(old: str, new: str) -> dict[str, object]:
            return {"file": "gate/x/tests/test_x.py", "from": f"'{old}'", "to": f"'{new}'", "test": [py]}

        before = [(py, "[one]"), (py, "[two]"), (py, "(case='one')"), (py, "(case='two')")]
        after = [(py, "[two]"), (py, "[three]"), (py, "(case='two')"), (py, "(case='three')")]
        first, second = literal("one", "two"), literal("two", "three")
        for name, literals in (("one first", [first, second]), ("two first", [second, first])):
            with self.subTest(name):
                self.assertEqual(_subtests([_map(literals=literals)], before, after), ([], []))

    def test_python_subtest_literal_maps_its_message_and_parameter(self) -> None:
        py = "py:gate.x.tests.test_x.X.test_a"
        m = _map(literals=[{"file": "gate/x/tests/test_x.py", "from": "'old'", "to": "'new'", "test": [py]}])
        before = [(py, "[old]"), (py, "(case='old')"), (py, "[kept] (n=1)")]
        after = [(py, "[new]"), (py, "(case='new')"), (py, "[kept] (n=1)")]
        self.assertEqual(_subtests([m], before, after), ([], []))

    def test_python_subtest_naming_a_renamed_go_test_of_its_package_is_equal(self) -> None:
        m = _map(go=[_go("internal/playback", "TestOld", "TestNew")])
        go_old, go_new = f"go:{CEP}/internal/playback.TestOld", f"go:{CEP}/internal/playback.TestNew"
        py = f"py:{LOAD}.LoadBudget.test_each_timing_entry_cap"
        before = [
            (go_old, ""),
            (py, ""),
            (py, "(pkg='internal/playback', test='TestOld')"),
            (py, f"(pkg='{CEP}/internal/playback', test='TestOld')"),
            (py, f"[entry] (id='{go_old}', n=1)"),
            (py, "(pkg='internal/playback', test='TestKept')"),
        ]
        after = [
            (go_new, ""),
            (py, ""),
            (py, "(pkg='internal/playback', test='TestNew')"),
            (py, f"(pkg='{CEP}/internal/playback', test='TestNew')"),
            (py, f"[entry] (id='{go_new}', n=1)"),
            (py, "(pkg='internal/playback', test='TestKept')"),
        ]
        self.assertEqual(_subtests([m], before, after), ([], []))

    def test_python_subtest_naming_a_moved_go_test_takes_its_new_package(self) -> None:
        m = _map(packages=[{"from": "internal/io", "to": "internal/cepio"}])
        py = f"py:{LOAD}.LoadBudget.test_each_timing_entry_cap"
        before = [(f"go:{CEP}/internal/io.TestA", ""), (py, "(pkg='internal/io', test='TestA')")]
        after = [(f"go:{CEP}/internal/cepio.TestA", ""), (py, "(pkg='internal/cepio', test='TestA')")]
        self.assertEqual(_subtests([m], before, after), ([], []))

    def test_python_subtest_naming_a_renamed_python_test_is_equal(self) -> None:
        m = _map(py=[_py("BreakIt2.test_entries_of", "test_entries_of_a_bomb")])
        old, new = f"{LOAD}.BreakIt2.test_entries_of", f"{LOAD}.BreakIt2.test_entries_of_a_bomb"
        py = "py:gate.bench.tests.test_nets.Nets.test_each_net"
        before = [(f"py:{old}", ""), (py, f"(py='{old}')"), (py, f"(id='py:{old}')")]
        after = [(f"py:{new}", ""), (py, f"(py='{new}')"), (py, f"(id='py:{new}')")]
        self.assertEqual(_subtests([m], before, after), ([], []))

    def test_python_subtest_parameter_changed_outside_a_mapped_rename_still_differs(self) -> None:
        m = _map(go=[_go("internal/playback", "TestOld", "TestNew")])
        py = f"py:{LOAD}.LoadBudget.test_each_timing_entry_cap"
        before = [
            (f"go:{CEP}/internal/playback.TestOld", ""),
            (f"go:{CEP}/internal/runtime.TestOld", ""),
            (py, "(pkg='internal/runtime', test='TestOld')"),  # the same name in a package the map leaves alone
            (py, "(test='TestOld')"),  # no package named beside it
            (py, "(pkg='internal/playback', test='TestKept')"),  # a value the map does not rename
        ]
        after = [
            (f"go:{CEP}/internal/playback.TestNew", ""),
            (f"go:{CEP}/internal/runtime.TestOld", ""),
            (py, "(pkg='internal/runtime', test='TestNew')"),
            (py, "(test='TestNew')"),
            (py, "(pkg='internal/playback', test='TestOther')"),
        ]
        self.assertEqual(
            _subtests([m], before, after),
            (
                [
                    f"testlist: - {py}/(pkg='internal/playback', test='TestKept')",
                    f"testlist: - {py}/(pkg='internal/runtime', test='TestOld')",
                    f"testlist: - {py}/(test='TestOld')",
                    f"testlist: + {py}/(pkg='internal/playback', test='TestOther')",
                    f"testlist: + {py}/(pkg='internal/runtime', test='TestNew')",
                    f"testlist: + {py}/(test='TestNew')",
                ],
                [],
            ),
        )

    def test_python_subtest_dropped_by_a_move_is_named(self) -> None:
        m = _map(files=[{"from": "gate/a/tests/test_x.py", "to": "gate/b/tests/test_x.py"}])
        old, new = "py:gate.a.tests.test_x.X.test_a", "py:gate.b.tests.test_x.X.test_a"
        before = [(old, ""), (old, "[one]"), (old, "[two]")]
        self.assertEqual(
            _subtests([m], before, [(new, ""), (new, "[one]")]),
            ([f"testlist: - {old}/[two] (the map makes it {new}/[two])"], []),
        )

    def test_a_lost_subtest_is_shown_by_the_name_it_had_before(self) -> None:
        m = _map(go=[_go("internal/playback", "TestOld", "TestNew")])
        go_old, go_new = f"go:{CEP}/internal/playback.TestOld", f"go:{CEP}/internal/playback.TestNew"
        py = f"py:{LOAD}.LoadBudget.test_each_timing_entry_cap"
        row = "(pkg='internal/playback', test='{}')".format
        # the map renames the Go test and the data row that names it stays: the subtest did not follow
        self.assertEqual(
            _subtests([m], [(go_old, ""), (py, row("TestOld"))], [(go_new, ""), (py, row("TestOld"))]),
            (
                [
                    f"testlist: - {py}/{row('TestOld')} (the map makes it {py}/{row('TestNew')})",
                    f"testlist: + {py}/{row('TestOld')}",
                ],
                [],
            ),
        )

    def test_a_lost_subtest_of_a_changed_test_is_shown_by_the_name_it_had_before(self) -> None:
        test = f"{GT}.TestX"
        m = _map(changed=[_changed(test)])
        idmap = dataclasses.replace(
            testlist.id_map_of([("m.json", m)], [test], before_rev="B"),
            literals={test: (("old case", "new case"),)},
        )
        self.assertEqual(
            testlist.subtest_lines([(test, "old_case"), (test, "kept")], [(test, "kept")], idmap),
            ([], [f"testlist: lost {test}/old_case"]),
        )
        self.assertEqual(testlist.subtest_lines([(test, "old_case")], [(test, "new_case")], idmap), ([], []))

    def test_removed_tests_elements_are_dropped(self) -> None:
        removed = {"id": f"{GT}.TestGone", "what": "test", "proof": {"covered": "unchanged"}}
        before = [(f"{GT}.TestGone", ""), (f"{GT}.TestGone", "a"), (f"{GT}.TestX", "b")]
        self.assertEqual(_subtests([_map(removed=[removed])], before, [(f"{GT}.TestX", "b")]), ([], []))

    def test_python_subtest_naming_a_removed_go_test_of_its_package_goes_with_it(self) -> None:
        gone, root = f"go:{CEP}/internal/playback.TestGone", f"go:{CEP}.TestRootGone"
        m = _map(removed=[_removed(gone), _removed(root)])
        py = f"py:{LOAD}.LoadBudget.test_each_timing_entry_cap"
        before = [
            (gone, ""),
            (root, ""),
            (py, ""),
            (py, "(pkg='internal/playback', test='TestGone')"),
            (py, f"(pkg='{CEP}/internal/playback', test='TestGone')"),
            (py, "(pkg='.', test='TestRootGone')"),
            (py, f"[entry] (id='{gone}', n=1)"),
            (py, "(pkg='internal/playback', test='TestKept')"),
        ]
        after = [(py, ""), (py, "(pkg='internal/playback', test='TestKept')")]
        self.assertEqual(_subtests([m], before, after), ([], []))

    def test_python_subtest_naming_a_removed_python_test_goes_with_it(self) -> None:
        old = f"{LOAD}.BreakIt2.test_entries_of"
        m = _map(removed=[_removed(f"py:{old}")])
        py = "py:gate.bench.tests.test_nets.Nets.test_each_net"
        before = [(f"py:{old}", ""), (py, ""), (py, f"(py='{old}')"), (py, f"(id='py:{old}')"), (py, "(py='kept')")]
        self.assertEqual(_subtests([m], before, [(py, ""), (py, "(py='kept')")]), ([], []))

    def test_python_subtest_naming_a_test_renamed_then_removed_goes_with_it(self) -> None:
        renamed = _map(go=[_go("internal/playback", "TestOld", "TestNew")])
        removed = _map(removed=[_removed(f"go:{CEP}/internal/playback.TestNew")])
        py = f"py:{LOAD}.LoadBudget.test_each_timing_entry_cap"
        before = [(f"go:{CEP}/internal/playback.TestOld", ""), (py, "(pkg='internal/playback', test='TestOld')")]
        self.assertEqual(_subtests([renamed, removed], before, []), ([], []))

    def test_python_subtest_naming_no_removed_test_exactly_is_still_named(self) -> None:
        gone = f"go:{CEP}/internal/playback.TestX"
        m = _map(removed=[_removed(gone)])
        py = f"py:{LOAD}.LoadBudget.test_each_timing_entry_cap"
        lost = [
            "(pkg='internal/playback', test='TestXYZ')",  # the removed name is a prefix of the value
            "(pkg='internal/playback', test='TestKept')",  # a test the map keeps
            "(pkg='internal/runtime', test='TestX')",  # the same name in a package the map leaves alone
            "(pkg='internal/playback/sub', test='TestX')",  # a package under the removed test's package
            "(test='TestX')",  # no package named beside it
            "(pkg='internal/playback', name=\"pkg='internal/playback', test='TestX'\")",  # one value holding both
            f"(id='{gone}/case')",  # a subtest of the removed test, not the test
            f"(id='x{gone}')",
            f"[{gone}]",  # a message, not a parameter
            "(pkg='internal/playback', test='TestX', at=<X object at 0x10>)",  # parameters that cannot be read
            f"[a] (id='{gone}')] (n=1)",  # the id in the message, the parameters after it
        ]
        before = [(gone, ""), (py, ""), *((py, sub) for sub in lost)]
        self.assertEqual(
            _subtests([m], before, [(py, "")]),
            ([f"testlist: - {py}/{sub}" for sub in sorted(lost)], []),
        )

    def test_python_subtest_naming_no_removed_python_test_exactly_is_still_named(self) -> None:
        old = f"{LOAD}.BreakIt2.test_entries_of"
        m = _map(removed=[_removed(f"py:{old}")])
        py = "py:gate.bench.tests.test_nets.Nets.test_each_net"
        lost = [f"(py='{old}_a_bomb')", f"(id='py:{old}x')", f"(py='{LOAD}.BreakIt2')", f"(py='x{old}')", f"[{old}]"]
        before = [(f"py:{old}", ""), (py, ""), *((py, sub) for sub in lost)]
        self.assertEqual(
            _subtests([m], before, [(py, "")]),
            ([f"testlist: - {py}/{sub}" for sub in sorted(lost)], []),
        )


SUB_MODULE = """import unittest


class X(unittest.TestCase):
    def test_a(self):
        with self.subTest("one"):
            pass
        with self.subTest(n=1):
            pass

    def test_b(self):
        with self.subTest("bad"):
            self.fail("planted")
"""


class PythonSubtestRun(unittest.TestCase):
    def test_python_passing_subtests_are_recorded(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        with tempfile.TemporaryDirectory() as tmp:
            with open(os.path.join(tmp, "test_sub.py"), "w", encoding="utf-8") as f:
                f.write(SUB_MODULE)
            elements, failed = testlist.py_run_elements(tmp, ["test_sub"], "rev")
        a = "py:test_sub.X.test_a"
        self.assertEqual(
            sorted(elements),
            [(a, ""), (a, "(n=1)"), (a, "[one]"), ("py:test_sub.X.test_b", ""), ("py:test_sub.X.test_b", "[bad]")],
        )
        self.assertEqual(failed, ["py:test_sub.X.test_b/[bad]"])

    def test_an_expected_failure_that_passes_is_a_result_of_its_own(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        t = "py:test_expected.X.test_a"
        unexpected = (t, "(unexpected success)")
        sides = []
        for body, ran, not_passed in (
            ("self.fail('a known fault')", [(t, "")], []),
            ("pass", [(t, ""), unexpected], [f"{t}/(unexpected success)"]),
        ):
            with self.subTest(body), tempfile.TemporaryDirectory() as tmp:
                with open(os.path.join(tmp, "test_expected.py"), "w", encoding="utf-8") as f:
                    f.write("import unittest\n\n\nclass X(unittest.TestCase):\n    @unittest.expectedFailure\n")
                    f.write(f"    def test_a(self):\n        {body}\n")
                elements, failed = testlist.py_run_elements(tmp, ["test_expected"], "rev")
                self.assertEqual((elements, failed), (ran, not_passed))
            sides.append(elements)
        self.assertEqual(
            testlist.subtest_lines(sides[0], sides[1], testlist.IdMap()),
            ([f"testlist: + {t}/(unexpected success)"], []),
        )

    def test_a_run_past_its_cap_is_killed_and_named(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        with tempfile.TemporaryDirectory() as tmp:
            with open(os.path.join(tmp, "test_hang.py"), "w", encoding="utf-8") as f:
                # A read of a pipe nobody writes: the test never ends on its own.
                f.write("import os, unittest\n\n\nclass H(unittest.TestCase):\n")
                f.write("    def test_h(self):\n        os.read(os.pipe()[0], 1)\n")
            with self.assertRaises(testlist.Failure) as caught:
                testlist.py_run_elements(tmp, ["test_hang"], "rev", timeout_s=1.0)
        self.assertEqual(
            str(caught.exception), "the Python subtest run of test_hang at rev: exit -15: killed by the wall clock"
        )

    def test_each_module_runs_alone_under_its_own_cap(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        modules = ["test_sub", "test_two", "gate.proofs.drivers.test_three"]
        with tempfile.TemporaryDirectory() as tmp:
            for module in modules:
                path = os.path.join(tmp, *module.split(".")) + ".py"
                os.makedirs(os.path.dirname(path), exist_ok=True)
                with open(path, "w", encoding="utf-8") as f:
                    f.write(SUB_MODULE)
            with mock.patch.object(testlist, "run_at_once", wraps=testlist.run_at_once) as pool:
                elements, failed = testlist.py_run_elements(tmp, modules, "rev")
        # argv is the interpreter, its flags, the program, the result file and the modules
        ran = [(run.argv[6:], run.timeout_s) for call in pool.call_args_list for run in call.args[0]]
        self.assertEqual(ran, [([modules[0]], 420.0), ([modules[1]], 420.0), ([modules[2]], 1200.0)])
        self.assertEqual(len(elements), 3 * 5)
        self.assertEqual(failed, [f"py:{module}.X.test_b/[bad]" for module in modules])


class PythonRunCap(unittest.TestCase):
    def test_a_modules_cap_is_the_base_and_its_kinds_budget(self) -> None:
        for module, cap in (
            ("gate.bench.tests.test_load", 420.0),
            ("gate.proofs.drivers.test_api_planted", 1200.0),
            # Only gate/proofs/drivers holds proof drivers; a module elsewhere under gate/proofs is an ordinary one.
            ("gate.proofs.tests.test_drivers", 420.0),
        ):
            with self.subTest(module=module):
                self.assertEqual(testlist.py_module_timeout_s(module), cap)


FAIL_MODULE = """import unittest


class F(unittest.TestCase):
    def test_f(self):
        self.fail("planted")
"""

# A test that writes its process id beside itself, then never ends on its own.
HANG_MODULE = """import os, unittest


class H(unittest.TestCase):
    def test_h(self):
        with open(os.path.join(os.getcwd(), "pid-" + __name__), "w", encoding="utf-8") as f:
            f.write(str(os.getpid()))
        os.read(os.pipe()[0], 1)
"""

# A test whose process is killed, once the hanging module has started when the two run at once, so that it ends first.
KILLED_MODULE = """import os, signal, time, unittest


class K(unittest.TestCase):
    def test_k(self):
        deadline = time.monotonic() + {wait_s}
        while not os.path.exists(os.path.join(os.getcwd(), "pid-test_hang")) and time.monotonic() < deadline:
            os.sched_yield()
        os.kill(os.getpid(), signal.SIGKILL)
"""


def _write_modules(directory: str, modules: Mapping[str, str]) -> list[str]:
    for module, text in modules.items():
        with open(os.path.join(directory, f"{module}.py"), "w", encoding="utf-8") as f:
            f.write(text)
    return list(modules)


class PythonRunsAtOnce(unittest.TestCase):
    def test_several_at_once_give_what_one_at_a_time_gives(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        runs = {}
        with tempfile.TemporaryDirectory() as tmp:
            modules = _write_modules(
                tmp,
                {
                    "test_sub": SUB_MODULE,
                    "test_fail": FAIL_MODULE,
                    "test_tmp": TMP_MODULE,
                    "test_child": CHILD_MODULE.format(drawer="mktemp()", files=["a", "b"]),
                    "test_two": SUB_MODULE,
                },
            )
            for jobs in (1, 4):
                with mock.patch.object(testlist, "run_at_once", wraps=testlist.run_at_once) as pool:
                    runs[jobs] = testlist.py_run_elements(tmp, modules, "rev", jobs=jobs)
                self.assertEqual({call.args[1] for call in pool.call_args_list}, {jobs})
                # Every module once, then test_child, whose subtests name a directory mktemp drew, once more.
                self.assertEqual([len(call.args[0]) for call in pool.call_args_list], [5, 1])
        elements, failed = runs[1]
        # The witness that the runs had results to differ in: each module's tests and the two that fail.
        self.assertEqual(
            sorted({t.split(".")[0] for t, _ in elements}),
            ["py:test_child", "py:test_fail", "py:test_sub", "py:test_tmp", "py:test_two"],
        )
        self.assertEqual(failed, ["py:test_sub.X.test_b/[bad]", "py:test_fail.F.test_f", "py:test_two.X.test_b/[bad]"])
        self.assertEqual(runs[4], runs[1])

    def test_a_module_killed_or_past_its_cap_fails_as_the_first_of_them_in_order(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        hang = "the Python subtest run of test_hang at rev: exit -15: killed by the wall clock"
        killed = "the Python subtest run of test_killed at rev: exit -9: "
        for order, expected in (
            (["test_sub", "test_hang", "test_killed", "test_two"], hang),
            (["test_sub", "test_killed", "test_hang", "test_two"], killed),
        ):
            for jobs in (1, 4):
                with self.subTest(order=order, jobs=jobs), tempfile.TemporaryDirectory() as tmp:
                    texts = {
                        "test_hang": HANG_MODULE,
                        "test_killed": KILLED_MODULE.format(wait_s=CAP_S if jobs > 1 else 0),
                    }
                    _write_modules(tmp, {m: texts.get(m, SUB_MODULE) for m in order})
                    with self.assertRaises(testlist.Failure) as caught:
                        testlist.py_run_elements(tmp, order, "rev", timeout_s=5.0, jobs=jobs)
                    self.assertEqual(str(caught.exception), expected)
                    pid_file = os.path.join(tmp, "pid-test_hang")
                    # One at a time, the killed module ends the run before the hanging one starts; at once, the
                    # hanging one has started, and it is gone, not left running.
                    self.assertEqual(os.path.exists(pid_file), jobs > 1 or order.index("test_hang") == 1)
                    if os.path.exists(pid_file):
                        with open(pid_file, encoding="utf-8") as f:
                            self.assertFalse(alive(int(f.read())))

    def test_the_default_number_at_once_is_the_gates_workers(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        with tempfile.TemporaryDirectory() as tmp:
            modules = _write_modules(tmp, {"test_sub": SUB_MODULE})
            # The setting given, and the environment as it is: the count is workers.parse's either way.
            for environ in ({workers.NAME: "3"}, {}):
                with (
                    self.subTest(environ=environ),
                    mock.patch.dict(os.environ, environ),
                    mock.patch.object(testlist, "run_at_once", wraps=testlist.run_at_once) as pool,
                ):
                    at_once = workers.parse(os.environ)
                    testlist.py_run_elements(tmp, modules, "rev")
                self.assertEqual(pool.call_args.args[1], 3 if environ else at_once)

    def test_a_stop_kills_every_module_running(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        with tempfile.TemporaryDirectory() as tmp:
            hung = ["test_h1", "test_h2", "test_h3"]
            _write_modules(tmp, dict.fromkeys(hung, HANG_MODULE))
            program = (
                "import signal, sys; sys.path.insert(0, sys.argv[1]); from gate import term; "
                "from gate.bench import testlist; signal.signal(signal.SIGCHLD, signal.SIG_DFL); term.install(); "
                "testlist.py_run_elements(sys.argv[2], sys.argv[3:], 'rev', jobs=3)"
            )
            with open(os.path.join(tmp, "stdout"), "wb") as out:
                proc = subprocess.Popen(
                    [sys.executable, "-I", "-B", "-c", program, REPO, tmp, *hung],
                    stdin=subprocess.DEVNULL,
                    stdout=out,
                    stderr=subprocess.STDOUT,
                    start_new_session=True,
                )
            self.addCleanup(proc.wait)
            self.addCleanup(_kill_group, proc.pid)
            files = [os.path.join(tmp, f"pid-{m}") for m in hung]

            def pids() -> list[int]:
                if proc.poll() is not None:
                    with open(os.path.join(tmp, "stdout"), "rb") as f:
                        raise AssertionError(f"the run ended before its modules started: {f.read()!r}")
                read = []
                for name in files:
                    with contextlib.suppress(FileNotFoundError, ValueError), open(name, encoding="utf-8") as f:
                        read.append(int(f.read()))
                return read if len(read) == len(files) else []

            running = wait.until("every hung module to write its pid", pids, cap_s=CAP_S)
            for pid in running:
                self.addCleanup(_kill, pid)
            self.assertTrue(all(alive(pid) for pid in running))
            os.kill(proc.pid, signal.SIGTERM)
            self.assertNotEqual(proc.wait(timeout=CAP_S), 0)
            self.assertEqual([pid for pid in running if alive(pid)], [])

    def test_proof_drivers_run_within_their_share_and_the_other_modules_fill_the_pool(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        heavy = [True, True, True, False, False]
        for at_once, heavy_at_once, starts, most in ((4, 2, [0, 1, 3, 4, 2], (4, 2)), (1, 1, [0, 1, 2, 3, 4], (1, 1))):
            with self.subTest(at_once=at_once), tempfile.TemporaryDirectory() as tmp:
                runs = [
                    testlist.Run(
                        argv=[sys.executable, "-I", "-B", "-c", "pass", str(k)],
                        cwd=tmp,
                        env=dict(os.environ),
                        timeout_s=CAP_S,
                        heavy=h,
                    )
                    for k, h in enumerate(heavy)
                ]
                results, events = _timeline(runs, at_once, heavy_at_once)
                self.assertEqual([None if r is None else r.exit for r in results], [0] * len(runs))
                live: set[int] = set()
                seen = (0, 0)
                for event, k in events:
                    if event == "start":
                        live.add(k)
                    else:
                        live.discard(k)
                    seen = (max(seen[0], len(live)), max(seen[1], sum(heavy[i] for i in live)))
                # Four at once: the first two drivers and both other modules start together, and the third driver
                # waits for a driver to end. One at a time: each in order.
                self.assertEqual([k for event, k in events if event == "start"], starts)
                self.assertEqual(seen, most)

    def test_each_proof_driver_is_given_its_share_of_the_workers(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        drivers = [f"gate.proofs.drivers.test_d{n}" for n in (1, 2, 3)]
        modules = [*drivers, "test_light"]
        with tempfile.TemporaryDirectory() as tmp:
            for module in modules:
                path = os.path.join(tmp, *module.split(".")) + ".py"
                os.makedirs(os.path.dirname(path), exist_ok=True)
                with open(path, "w", encoding="utf-8") as f:
                    f.write(WORKERS_MODULE)
            # workers.split among 3 drivers: of 4 workers 2 drivers at once with 2 each; of 9, 3 with 3; of 1, 1 with 1.
            for jobs, heavy_at_once, share in ((4, 2, "2"), (9, 3, "3"), (1, 1, "1")):
                with (
                    self.subTest(jobs=jobs),
                    mock.patch.dict(os.environ, {workers.NAME: "7"}),
                    mock.patch.object(testlist, "run_at_once", wraps=testlist.run_at_once) as pool,
                ):
                    elements, failed = testlist.py_run_elements(tmp, modules, "rev", jobs=jobs)
                self.assertEqual(failed, [])
                given = {module: share if module in drivers else "7" for module in modules}
                self.assertEqual(
                    sorted(elements),
                    sorted(
                        element
                        for module in modules
                        for element in (
                            (f"py:{module}.W.test_w", ""),
                            (f"py:{module}.W.test_w", f"(workers='{given[module]}')"),
                        )
                    ),
                )
                first = pool.call_args_list[0]  # each module's first run; no module runs a second time
                self.assertEqual([run.heavy for run in first.args[0]], [True, True, True, False])
                self.assertEqual((first.args[1], first.kwargs["heavy_at_once"]), (jobs, heavy_at_once))


def _timeline(
    runs: list[testlist.Run], at_once: int, heavy_at_once: int
) -> tuple[list[testlist.gorun.Result | None], list[tuple[str, int]]]:
    """run_at_once's results, and its starts and ends in the order it made them: ("start", k) as it starts run k (the
    last word of its argv), ("end", k) as it takes run k's result."""
    events: list[tuple[str, int]] = []
    real = testlist.term.popen

    def popen(argv: list[str], **kwargs: object) -> subprocess.Popen[bytes]:
        events.append(("start", int(argv[-1])))
        return real(argv, **kwargs)

    def settles(k: int, result: testlist.gorun.Result) -> bool:
        events.append(("end", k))
        return False

    with mock.patch.object(testlist.term, "popen", popen):
        results = testlist.run_at_once(runs, at_once, settles, heavy_at_once=heavy_at_once)
    return results, events


# A test whose one subtest names the worker count its process was given.
WORKERS_MODULE = """import os, unittest


class W(unittest.TestCase):
    def test_w(self):
        with self.subTest(workers=os.environ.get("VORSAR_CEP_WORKERS")):
            pass
"""


def _kill(pid: int) -> None:
    with contextlib.suppress(ProcessLookupError, PermissionError):
        os.kill(pid, signal.SIGKILL)


def _kill_group(pgid: int) -> None:
    with contextlib.suppress(ProcessLookupError, PermissionError):
        os.killpg(pgid, signal.SIGKILL)


# Subtests whose parameters hold a path in a directory tempfile makes afresh on every run, as gate tests do.
TMP_MODULE = """import os, tempfile, unittest


class T(unittest.TestCase):
    def test_a(self):
        with tempfile.TemporaryDirectory() as tmp:
            with self.subTest(argv=["--timing", os.path.join(tmp, "timing.json"), "--", "./..."]):
                pass
        with tempfile.TemporaryDirectory(prefix="gate-toolchain-") as tmp:
            with self.subTest(argv=os.path.join(tmp, "bad")):
                pass

    def test_b(self):
        for _ in range(2):
            with tempfile.TemporaryDirectory(prefix="gate-") as tmp:
                with self.subTest(path=os.path.join(tmp, "registry.json")):
                    pass
"""

# One test whose body a case of PythonTempPaths writes: it runs two subtests.
LOOP_TEST = "py:test_tmp.T.test_a"
LOOP_MODULE = """import os, tempfile, unittest


class T(unittest.TestCase):
    def test_a(self):
        {body}
"""


# One test that names two files of a directory another process made under a name of its own drawing: a Python child, the
# mktemp command, or a fork of the test process.
CHILD_MODULE = """import os, shutil, subprocess, sys, tempfile, unittest


def said(*argv):
    return subprocess.run(argv, stdin=subprocess.DEVNULL, capture_output=True, text=True, check=True).stdout.strip()


def python(**names):
    return said(sys.executable, "-I", "-c", f"import tempfile; print(tempfile.mkdtemp(**{{names!r}}))")


def mktemp():
    return said("mktemp", "-d")


def fork():
    read, write = os.pipe()
    pid = os.fork()
    if pid == 0:
        os.write(write, tempfile.mkdtemp().encode())
        os._exit(0)
    os.close(write)
    with open(read, encoding="utf-8") as f:
        made = f.read()
    os.waitpid(pid, 0)
    return made


class T(unittest.TestCase):
    def test_a(self):
        made = {drawer}
        self.addCleanup(shutil.rmtree, made)
        for name in {files}:
            with self.subTest(path=os.path.join(made, name + ".json")):
                pass
"""


class PythonTempPaths(unittest.TestCase):
    def test_the_same_subtest_in_two_runs_with_two_temporary_paths_is_equal(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        with tempfile.TemporaryDirectory() as tmp:
            with open(os.path.join(tmp, "test_tmp.py"), "w", encoding="utf-8") as f:
                f.write(TMP_MODULE)
            sides = [testlist.py_run_elements(tmp, ["test_tmp"], rev) for rev in ("before", "after")]
        a, b = "py:test_tmp.T.test_a", "py:test_tmp.T.test_b"
        root = tempfile.gettempdir()
        expected = [
            (a, ""),
            (a, f"(argv='{root}/gate-toolchain-<rand1>/bad')"),
            (a, f"(argv=['--timing', '{root}/tmp<rand1>/timing.json', '--', './...'])"),
            (b, ""),
            (b, f"(path='{root}/gate-<rand1>/registry.json')"),
            (b, f"(path='{root}/gate-<rand1>/registry.json')"),
        ]
        for elements, failed in sides:
            self.assertEqual((sorted(elements), failed), (expected, []))
        self.assertEqual(testlist.subtest_lines(sides[0][0], sides[1][0], testlist.IdMap()), ([], []))

    def _differences(self, before: str, after: str) -> list[str]:
        """The subtest lines of a commit that changes test_a's body from before to after, each side run for real in a
        directory of its own."""
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        sides = []
        for body in (before, after):
            with tempfile.TemporaryDirectory() as tmp:
                with open(os.path.join(tmp, "test_tmp.py"), "w", encoding="utf-8") as f:
                    f.write(LOOP_MODULE.format(body=body))
                elements, failed = testlist.py_run_elements(tmp, ["test_tmp"], "a revision")
            self.assertEqual((len(elements), failed), (3, []))  # the test and its two subtests ran
            sides.append(elements)
        differences, printed = testlist.subtest_lines(sides[0], sides[1], testlist.IdMap())
        self.assertEqual(printed, [])
        return differences

    def test_a_lost_subtest_naming_its_case_by_a_fixed_temporary_path_differs(self) -> None:
        # "expected" and "case_one" are eight of the characters tempfile draws: only a name it drew is random
        for kept, lost in (
            ("/tmp/case_a", "/tmp/case_b"),
            ("/tmp/expected.json", "/tmp/actual.json"),
            ("/tmp/case_one", "/tmp/case_two"),
            ("/tmp/tmpcase_one/x", "/tmp/tmpcase_two/x"),
        ):
            with self.subTest(kept):
                loop = "for path in ({!r}, {!r}):\n            with self.subTest(path=path): pass"
                self.assertEqual(
                    self._differences(loop.format(kept, lost), loop.format(kept, kept)),
                    [f"testlist: - {LOOP_TEST}/(path='{lost}')", f"testlist: + {LOOP_TEST}/(path='{kept}')"],
                )

    def test_a_lost_subtest_naming_its_case_by_tempfiles_prefix_or_suffix_differs(self) -> None:
        root = tempfile.gettempdir()
        loop = (
            "for {key} in ({first!r}, {second!r}):\n            with tempfile.NamedTemporaryFile({key}={key}) as f:\n"
            "                with self.subTest(path=f.name): pass"
        )
        for key, kept, lost, left, right in (
            ("prefix", "ok-", "bad-", "ok-<rand1>", "bad-<rand1>"),
            ("suffix", ".json", ".txt", "tmp<rand1>.json", "tmp<rand1>.txt"),
            ("suffix", "_expected", "_actuals", "tmp<rand1>_expected", "tmp<rand1>_actuals"),
        ):
            with self.subTest(kept):
                before = loop.format(key=key, first=kept, second=lost)
                after = loop.format(key=key, first=kept, second=kept)
                self.assertEqual(
                    self._differences(before, after),
                    [
                        f"testlist: - {LOOP_TEST}/(path='{root}/{right}')",
                        f"testlist: + {LOOP_TEST}/(path='{root}/{left}')",
                    ],
                )
                self.assertEqual(self._differences(before, before), [])

    def test_the_same_subtest_naming_a_file_of_the_worktree_is_equal_in_two_worktrees(self) -> None:
        loop = "for name in ('a.json', 'b.json'):\n            path = os.path.join(os.getcwd(), name)\n"
        loop += "            with self.subTest(path=path): pass"
        self.assertEqual(self._differences(loop, loop), [])
        self.assertEqual(
            self._differences(loop, loop.replace("b.json", "a.json")),
            [
                f"testlist: - {LOOP_TEST}/(path='<worktree>/b.json')",
                f"testlist: + {LOOP_TEST}/(path='<worktree>/a.json')",
            ],
        )

    def test_two_subtests_differing_only_by_their_temporary_paths_stay_two(self) -> None:
        b = "py:test_tmp.T.test_b"
        names = ("a1b2c3d4", "e5f6g7h8")
        one, two = (
            (b, testlist.unify_run_paths(f"(path='/tmp/gate-{name}/registry.json')", names, "/w")) for name in names
        )
        self.assertEqual(one, two)
        self.assertEqual(
            testlist.subtest_lines([(b, ""), one, two], [(b, ""), one], testlist.IdMap()),
            ([f"testlist: - {b}/(path='/tmp/gate-<rand1>/registry.json')"], []),
        )

    def test_two_random_names_of_one_subtest_stay_apart(self) -> None:
        root = tempfile.gettempdir()
        loop = (
            "with tempfile.TemporaryDirectory() as a, tempfile.TemporaryDirectory() as b:\n"
            "            for pair in {}:\n                with self.subTest(pair=pair): pass"
        )
        apart, alike = (f"{LOOP_TEST}/(pair=('{root}/tmp<rand1>', '{root}/tmp<rand{n}>'))" for n in (2, 1))
        self.assertEqual(
            self._differences(loop.format("((a, b), (b, a))"), loop.format("((a, a), (b, b))")),
            [f"testlist: - {apart}"] * 2 + [f"testlist: + {alike}"] * 2,
        )
        self.assertEqual(self._differences(loop.format("((a, b), (b, a))"), loop.format("((b, a), (a, b))")), [])

    def test_a_random_name_a_child_process_drew_is_recognised(self) -> None:
        root = tempfile.gettempdir()
        for drawer, expected in (
            ("python()", "tmp<rand1>"),
            ("python(prefix='gate-')", "gate-<rand1>"),
            ("python(prefix='ok_')", "ok_<rand1>"),
            ("mktemp()", "tmp.<rand1>"),
            ("fork()", "tmp<rand1>"),
        ):
            with self.subTest(drawer):
                before, after = (self._child_module_run(drawer, files) for files in (("a", "b"), ("a", "a")))
                a, b = (f"(path='{root}/{expected}/{name}.json')" for name in ("a", "b"))
                self.assertEqual([sub for _, sub in before], ["", a, b])
                self.assertEqual(testlist.subtest_lines(before, before, testlist.IdMap()), ([], []))
                self.assertEqual(
                    testlist.subtest_lines(before, after, testlist.IdMap())[0],
                    [f"testlist: - {LOOP_TEST}/{b}", f"testlist: + {LOOP_TEST}/{a}"],
                )

    def _child_module_run(self, drawer: str, files: tuple[str, str]) -> list[testlist.Element]:
        """The elements of CHILD_MODULE's one test, whose two subtests name files in the directory drawer makes."""
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        with tempfile.TemporaryDirectory() as tmp:
            with open(os.path.join(tmp, "test_tmp.py"), "w", encoding="utf-8") as f:
                f.write(CHILD_MODULE.format(drawer=drawer, files=files))
            elements, failed = testlist.py_run_elements(tmp, ["test_tmp"], "a revision")
        self.assertEqual(failed, [])
        return elements

    def test_a_name_made_up_by_the_test_is_not_taken_for_a_random_one(self) -> None:
        # "casecase1" stands nowhere in the test's source, but each run names it again
        loop = "for n in {}:\n            with self.subTest(path=f'/tmp/{{\"case\" * 2}}{{n}}'): pass"
        self.assertEqual(
            self._differences(loop.format("(1, 2)"), loop.format("(1, 1)")),
            [
                f"testlist: - {LOOP_TEST}/(path='/tmp/casecase2')",
                f"testlist: + {LOOP_TEST}/(path='/tmp/casecase1')",
            ],
        )

    def test_a_second_run_that_differs_in_more_than_its_names_explains_none(self) -> None:
        # Each case's second run finds the marker its first one left: it fails, or runs one subtest fewer.
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        name = f"(path='/tmp/{'case' * 2}1')"
        for again, failed in (("self.fail('planted')", [LOOP_TEST]), ("return", [])):
            with self.subTest(again), tempfile.TemporaryDirectory() as tmp:
                body = (
                    f"if os.path.exists('ran'): {again}\n        open('ran', 'w').close()\n"
                    "        with self.subTest(path=f'/tmp/{\"case\" * 2}1'): pass"
                )
                with open(os.path.join(tmp, "test_tmp.py"), "w", encoding="utf-8") as f:
                    f.write(LOOP_MODULE.format(body=body))
                self.assertEqual(
                    testlist.py_run_elements(tmp, ["test_tmp"], "a revision"),
                    ([(LOOP_TEST, ""), (LOOP_TEST, name)], failed),
                )

    def test_only_a_drawn_name_and_the_worktree_are_replaced(self) -> None:
        drawn = frozenset({"yrhwlzfj", "ts9uxji2", "xcxn__fz", "q1w2e3r4", "k2j4h5g6"})
        worktree = "/tmp/mutate-wt-m1n2b3v4/wt"
        cases = {
            "(argv=['--timing', '/tmp/tmpyrhwlzfj/timing.json', '--', './...'])": (
                "(argv=['--timing', '/tmp/tmp<rand1>/timing.json', '--', './...'])"
            ),
            "[('--tier', 'T9', '--registry', '/tmp/gate-ts9uxji2/registry.json')]": (
                "[('--tier', 'T9', '--registry', '/tmp/gate-<rand1>/registry.json')]"
            ),
            "(argv='/tmp/gate-toolchain-xcxn__fz/bad')": "(argv='/tmp/gate-toolchain-<rand1>/bad')",
            "(dir='/tmp/tmpyrhwlzfj')": "(dir='/tmp/tmp<rand1>')",
            "(p='/tmp/gate-row-k2j4h5g6/tmpq1w2e3r4.json')": "(p='/tmp/gate-row-<rand1>/tmp<rand2>.json')",
            "(p='/var/folders/cc/96ryh1p90/T/tmpyrhwlzfj/t')": "(p='/var/folders/cc/96ryh1p90/T/tmp<rand1>/t')",
            "(a='yrhwlzfjts9uxji2')": "(a='<rand1><rand2>')",
            # numbered in the order they first appear, a name that comes again by the number it has
            "(a='/tmp/tmpyrhwlzfj', b='/tmp/tmpts9uxji2', c='/tmp/tmpyrhwlzfj/x')": (
                "(a='/tmp/tmp<rand1>', b='/tmp/tmp<rand2>', c='/tmp/tmp<rand1>/x')"
            ),
            "(p='/tmp/mutate-wt-m1n2b3v4/wt/gate/x.py')": "(p='<worktree>/gate/x.py')",
            # Not drawn in the run: another name of the same shape, one character short, or in capitals.
            "(p='/tmp/tmpa1b2c3d4/x')": "(p='/tmp/tmpa1b2c3d4/x')",
            "(p='/tmp/yrhwlzf/x')": "(p='/tmp/yrhwlzf/x')",
            "(p='/tmp/YRHWLZFJ/x')": "(p='/tmp/YRHWLZFJ/x')",
            "": "",
        }
        for raw, unified in cases.items():
            with self.subTest(raw):
                self.assertEqual(testlist.unify_run_paths(raw, drawn, worktree), unified)

    def test_a_parameter_changed_outside_the_random_name_still_differs(self) -> None:
        t = "py:gate.runner.tests.test_main.Cli.test_usage_errors"
        shape = "[('--tier', '{}', '--registry', '/tmp/gate-{}/{}.json')]"

        def ran(tier: str, name: str, file: str) -> list[testlist.Element]:
            return [(t, testlist.unify_run_paths(shape.format(tier, name, file), {name}, "/w"))]

        before = ran("T9", "ts9uxji2", "r")
        for tier, file in (("T8", "r"), ("T9", "s")):
            with self.subTest(tier=tier, file=file):
                self.assertEqual(
                    testlist.subtest_lines(before, ran(tier, "x1y2z3w4", file), testlist.IdMap()),
                    (
                        [
                            f"testlist: - {t}/{shape.format('T9', '<rand1>', 'r')}",
                            f"testlist: + {t}/{shape.format(tier, '<rand1>', file)}",
                        ],
                        [],
                    ),
                )
        self.assertEqual(testlist.subtest_lines(before, ran("T9", "x1y2z3w4", "r"), testlist.IdMap()), ([], []))


INHERIT_MODULE = """import unittest


class Base(unittest.TestCase):
    def test_a(self):
        pass


class Sub(Base):
    def test_b(self):
        pass


class Own(Base):
    def test_a(self):
        pass
"""


class PythonListing(unittest.TestCase):
    def test_listing_names_the_class_each_inherited_run_takes_its_method_from(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        with tempfile.TemporaryDirectory() as tmp:
            with open(os.path.join(tmp, "test_inherit.py"), "w", encoding="utf-8") as f:
                f.write(INHERIT_MODULE)
            ids, inherits = testlist.py_listing(tmp, ["test_inherit"], "rev")
        p = "py:test_inherit"
        self.assertEqual(sorted(ids), [f"{p}.Base.test_a", f"{p}.Own.test_a", f"{p}.Sub.test_a", f"{p}.Sub.test_b"])
        self.assertEqual(inherits, {f"{p}.Sub.test_a": f"{p}.Base.test_a"})


def _spellings(old: str, new: list[str], before: list[str], after: list[str]) -> list[tuple[str, str, str | None]]:
    return [(s.text, s.kind, s.near) for s in testlist.selector_spellings(old, new, before, after)]


NETS = "py:gate.bench.tests.test_nets"


class Spellings(unittest.TestCase):
    def test_go_renamed_test_is_its_name_as_a_word(self) -> None:
        old = f"{RT}.TestOld"
        self.assertEqual(_spellings(old, [f"{RT}.TestNew"], [old], [f"{RT}.TestNew"]), [("TestOld", "word", None)])

    def test_go_name_another_package_shares_is_near_its_directory(self) -> None:
        old, other = f"{RT}.TestOld", f"go:{CEP}/internal/plan.TestOld"
        self.assertEqual(_spellings(old, [], [old, other], [other]), [("TestOld", "word", "internal/runtime")])

    def test_go_moved_test_is_its_name_near_the_old_directory(self) -> None:
        old, new = f"go:{CEP}.TestTwo", f"go:{CEP}/conformance/scenario.TestTwo"
        self.assertEqual(_spellings(old, [new], [old], [new]), [("TestTwo", "moved", ".")])
        moved = f"{RT}.TestTwo"
        self.assertEqual(_spellings(moved, [new], [moved], [new]), [("TestTwo", "moved", "internal/runtime")])

    def test_go_subtest_literal_is_spelled_under_its_test(self) -> None:
        old = f"{RT}.TestX/a b"
        self.assertEqual(_spellings(old, [f"{RT}.TestX/c d"], [], []), [("TestX/a_b", "subtest", None)])

    def test_module_keeping_other_tests_is_no_stale_selector(self) -> None:
        old = f"{NETS}.NetsTest.test_a"
        before = [old, f"{NETS}.NetsTest.test_b", f"{NETS}.Other.test_a"]
        after = [f"{NETS}.NetsTest.test_b", f"{NETS}.Other.test_a"]
        self.assertEqual(
            _spellings(old, [], before, after), [("gate.bench.tests.test_nets.NetsTest.test_a", "dotted", None)]
        )
        unique = f"{NETS}.NetsTest.test_only_here"
        self.assertEqual(
            _spellings(unique, [], [*before, unique], before),
            [
                ("gate.bench.tests.test_nets.NetsTest.test_only_here", "dotted", None),
                ("test_only_here", "word", None),
            ],
        )

    def test_module_renamed_whole_leaves_its_dotted_name_stale(self) -> None:
        old, new = f"{NETS}.NetsTest.test_a", "py:gate.bench.tests.test_nets_rows.NetsTest.test_a"
        self.assertEqual(
            _spellings(old, [new], [old], [new]),
            [("gate.bench.tests.test_nets", "dotted", None), ("gate/bench/tests/test_nets.py", "path", None)],
        )

    def test_class_moved_whole_is_spelled_as_module_and_class(self) -> None:
        old, new = f"{NETS}.NetsTest.test_a", "py:gate.bench.tests.test_rows.NetsTest.test_a"
        before, after = [old, f"{NETS}.Other.test_b"], [new, f"{NETS}.Other.test_b"]
        self.assertEqual(
            _spellings(old, [new], before, after), [("gate.bench.tests.test_nets.NetsTest", "dotted", None)]
        )

    def test_reshape_deleted_path_is_a_spelling(self) -> None:
        m = _map(
            reshapes=[
                {
                    "dir": "internal/event",
                    "from": ["s3_2b_2_test.go", "keep_test.go"],
                    "to": ["keep_test.go", "decode_test.go"],
                }
            ]
        )
        self.assertEqual(
            [(old, s.text, s.kind, s.near) for old, s in testlist.map_spellings(m)],
            [
                ("internal/event/s3_2b_2_test.go", "internal/event/s3_2b_2_test.go", "path", None),
                ("internal/event/s3_2b_2_test.go", "s3_2b_2_test.go", "path", "internal/event"),
            ],
        )

    def test_test_move_spells_each_moved_name_under_its_old_module(self) -> None:
        move = {
            "from": "gate.runner.tests.test_gomods",
            "to": "gate.runner.tests.test_deps",
            "decls": ["BuiltMark"],
            "copies": [{"from": "gate.runner.tests.test_gomods:helper", "to": "gate.runner.tests.test_deps:helper"}],
        }
        self.assertEqual(
            [(old, s.text, s.kind, s.near) for old, s in testlist.map_spellings(_map(moves=[move]))],
            [
                ("gate.runner.tests.test_gomods.BuiltMark", "gate.runner.tests.test_gomods.BuiltMark", "dotted", None),
                ("gate.runner.tests.test_gomods.helper", "gate.runner.tests.test_gomods.helper", "dotted", None),
            ],
        )


class RunSelection(unittest.TestCase):
    def test_importers_of_a_changed_support_module_run(self) -> None:
        sources = {
            "gate.x.tests.support_rows": "import json\n",
            "gate.x.tests.helper": "from gate.x.tests import support_rows\n",
            "gate.x.tests.test_a": "from gate.x.tests.helper import thing\n",
            "gate.x.tests.test_b": "from . import support_rows\n",
            "gate.x.tests.test_c": "import gate.x.tests.support_rows as s\n",
            "gate.x.tests.test_d": "import json\n",
        }
        self.assertEqual(
            testlist.py_importers(sources, {"gate.x.tests.support_rows"}),
            {
                "gate.x.tests.support_rows",
                "gate.x.tests.helper",
                "gate.x.tests.test_a",
                "gate.x.tests.test_b",
                "gate.x.tests.test_c",
            },
        )

    def test_modules_naming_a_changed_file_or_its_directory_may_read_it(self) -> None:
        sources = {
            "gate.x.tests.support": 'REGISTRY = os.path.join(GATE, "registry.json")\n',
            "gate.x.tests.test_name": 'CASES = "gate/x/cases.json"\n',
            "gate.x.tests.test_folder": "ALLOW = f'tools/allowlists/{name}.json'\n",
            "gate.x.tests.test_lists": 'for p in (ROOT / "docs").rglob("*.md"):\n    pass\n',
            "gate.x.tests.test_names_docs": 'PLAN = os.path.join(ROOT, "docs", "plan.md")\n',
            "gate.x.tests.test_law": 'LAW = os.path.join("gate", "law.json")\n',
            "gate.x.tests.test_word": "registry = cases = allowlists = None  # registry.json is not in a string here\n",
        }
        data = {"gate/law.json": '{"files": [{"path": "go.mod", "kind": "mod"}]}'}
        for changed, readers in (
            (["gate/registry.json"], {"gate.x.tests.support", "gate.x.tests.test_name", "gate.x.tests.test_law"}),
            (["gate/x/cases.json"], {"gate.x.tests.test_name"}),
            (["tools/allowlists/smells.json"], {"gate.x.tests.test_folder"}),
            (["docs/sprints/s9/m.json"], {"gate.x.tests.test_lists"}),
            (["go.mod"], {"gate.x.tests.test_law", "gate.x.tests.test_name"}),
            (["internal/expr/expr_test.go"], set()),
        ):
            with self.subTest(changed=changed):
                self.assertEqual(testlist.py_readers(sources, data, changed), readers)

    def test_changed_packages_and_mapped_tests_are_run(self) -> None:
        m = _map(moves=[{"from": ".", "to": "conformance/scenario", "decls": ["cep_test.TestTwo"]}])
        idmap = testlist.id_map_of([("m.json", m)], [f"go:{CEP}.TestTwo"], before_rev="B")
        changed = [
            "internal/plan/plan_test.go",
            "internal/plan/plan.go",
            "gate/x/tests/test_a.py",
            "docs/x.md",
            "gate/proofs/internal/control/c_test.go",
        ]
        self.assertEqual(
            testlist.go_run_dirs(changed, idmap),
            [".", "conformance/scenario", "gate/proofs/internal/control", "internal/plan"],
        )

    def test_a_test_that_fails_at_either_side_exits_2(self) -> None:
        events = "\n".join(
            json.dumps(e)
            for e in (
                {"Action": "run", "Package": f"{CEP}/internal/plan", "Test": "TestX"},
                {"Action": "output", "Package": f"{CEP}/internal/plan", "Test": "TestX", "Output": "=== RUN   TestX\n"},
                {
                    "Action": "output",
                    "Package": f"{CEP}/internal/plan",
                    "Test": "TestX",
                    "Output": "    x_test.go:9: boom\n",
                },
                {"Action": "fail", "Package": f"{CEP}/internal/plan", "Test": "TestX"},
            )
        )
        with self.assertRaises(testlist.Failure) as caught:
            testlist.ensure_passed(events, "abc123")
        self.assertEqual(
            str(caught.exception), f"go:{CEP}/internal/plan.TestX did not pass at abc123: x_test.go:9: boom"
        )
        testlist.ensure_passed(json.dumps({"Action": "run", "Package": "p", "Test": "TestY"}), "abc123")

    def test_the_unit_rows_timeout_bounds_a_go_run(self) -> None:
        registry = json.dumps({"rows": [{"id": "lint", "timeout_s": 60}, {"id": "unit", "timeout_s": 600}]})
        self.assertEqual(testlist.unit_timeout_s(registry), 600)
        with self.assertRaises(testlist.Failure):
            testlist.unit_timeout_s(json.dumps({"rows": []}))


CEP_MODULE = "module github.com/vorsar/cep\n\ngo 1.22\n"
CEP_PROOFS = "module github.com/vorsar/cep/gate/proofs\n\ngo 1.22\n"
CASES_TEST = """package a

import "testing"

func Test{name}(t *testing.T) {{
	for _, c := range []string{{{cases}}} {{
		t.Run(c, func(t *testing.T) {{}})
	}}
}}
"""
# Package a's test file for the order runs, each passing go test in its own order: {name} stands alone; needs
# TestAaa's write; fails when one of the four others ran before it.
LEANS = """package a

import "testing"

var ready bool

func TestAaa(t *testing.T) {{ ready = true }}

func TestSpoils1(t *testing.T) {{}}

func TestSpoils2(t *testing.T) {{}}

func TestSpoils3(t *testing.T) {{}}

func Test{name}(t *testing.T) {{
	if !ready {{
		t.Fatal("ready was never set")
	}}
}}
"""
STANDS = LEANS.replace('t.Fatal("ready was never set")', "ready = true")
SPOILED = """package a

import "testing"

var spoiled bool

func Test{name}(t *testing.T) {{
	if spoiled {{
		t.Fatal("another test ran first")
	}}
}}

func TestAaa(t *testing.T) {{ spoiled = true }}

func TestSpoils1(t *testing.T) {{ spoiled = true }}

func TestSpoils2(t *testing.T) {{ spoiled = true }}

func TestSpoils3(t *testing.T) {{ spoiled = true }}
"""
# TestAaa makes a file in the package's directory and one in the temporary folder, each when it is not there; the named
# test needs the second.
LEAVES = """package a

import (
	"os"
	"testing"
)

func TestAaa(t *testing.T) {{
	for _, path := range []string{{"left.txt", os.TempDir() + "/left.txt"}} {{
		if _, err := os.Stat(path); err == nil {{
			continue
		}}
		if err := os.WriteFile(path, nil, 0o600); err != nil {{
			t.Fatal(err)
		}}
	}}
}}

func Test{name}(t *testing.T) {{
	if _, err := os.Stat(os.TempDir() + "/left.txt"); err != nil {{
		t.Fatal("no file was left")
	}}
}}
"""
# A test file of package b that declares no test, only the TestMain that runs the package's tests.
MAIN_ONLY = """package b_test

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}
"""
LEANS_ALONE = r"testlist: github\.com/vorsar/cep/a: Test{} fails when it runs alone: exit 1{}, at the {} revision {}"
MORE = r" \(and [1-9] more above\)"  # the seeds whose order runs TestAaa after the test that needs it
SUBTEST_PY = """import unittest


class X(unittest.TestCase):
    def test_one(self):
        for n in (1, 2):
            with self.subTest(n=n):
                pass
"""


READS_PY = """import json
import os
import unittest


class X(unittest.TestCase):
    def test_one(self):
        with open(os.path.join(os.path.dirname(__file__), "cases.json"), encoding="utf-8") as f:
            self.assertTrue(json.load(f)["ok"])
"""


INHERIT_PY = """import unittest


class Base(unittest.TestCase):
    def {name}(self):
        pass


class Sub(Base):
    pass
"""


class MappedAdapter(unittest.TestCase):
    """compare_revisions with a map, on a temporary repository of the github.com/vorsar/cep module: the ids mapped,
    then each changed or mapped package and module run for its subtests at both sides."""

    write = Adapter.write
    git = Adapter.git
    commit = Adapter.commit
    run_testlist = Adapter.run_testlist

    def setUp(self) -> None:
        faulthandler.dump_traceback_later(CAP_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo = os.path.join(tmp.name, "repo")
        self.env = git_env()
        files = {
            "go.mod": CEP_MODULE,
            "a/a.go": "package a\n",
            "a/a_test.go": CASES_TEST.format(name="Old", cases='"case one", "case two"'),
            "gate/proofs/go.mod": CEP_PROOFS,
            "gate/proofs/p/p_test.go": P_TEST,
            "gate/registry.json": json.dumps({"rows": [{"id": "unit", "timeout_s": 120}]}),
            "gate/__init__.py": "",
            "gate/x/__init__.py": "",
            "gate/x/tests/__init__.py": "",
            "gate/x/tests/test_x.py": SUBTEST_PY,
        }
        for name, text in files.items():
            self.write(name, text)
        self.git("init", "-q", "-b", "main")
        self.commit("good")
        self.good = self.git("rev-parse", "HEAD").strip()

    def go_rename(self, cases: str) -> None:
        self.write("a/a_test.go", CASES_TEST.format(name="New", cases=cases))
        self.write(
            "m.json",
            json.dumps(
                {
                    "schema": 2,
                    "commit": "test(a): TestOld is TestNew",
                    "go": [{"pkg": f"{CEP}/a", "object": "TestOld", "to": "TestNew"}],
                }
            ),
        )
        self.commit("rename")

    def test_adapter_go_rename_with_its_map_exits_0(self) -> None:
        self.go_rename('"case one", "case two"')
        self.assertEqual(
            self.run_testlist(self.good, "HEAD", "--map", "m.json"), (0, "testlist: 2 Go and 1 Python tests equal\n")
        )

    def test_adapter_go_rename_dropping_a_subtest_is_named(self) -> None:
        self.go_rename('"case one"')
        self.assertEqual(
            self.run_testlist(self.good, "HEAD", "--map", "m.json"),
            (1, f"testlist: - go:{CEP}/a.TestOld/case_two (the map makes it go:{CEP}/a.TestNew/case_two)\n"),
        )

    def order_rename(
        self, before: str, after: str, *flags: str, also: Mapping[str, str] | None = None
    ) -> tuple[int, str]:
        """testlist over a commit renaming TestOld to TestNew in package a, whose test file is before, then after; the
        commit adds the files of also."""
        self.write("a/a_test.go", before)
        self.commit("base")
        base = self.git("rev-parse", "HEAD").strip()
        self.write("a/a_test.go", after)
        for path, text in (also or {}).items():
            self.write(path, text)
        entry = {"pkg": f"{CEP}/a", "object": "TestOld", "to": "TestNew"}
        self.write("m.json", json.dumps({"schema": 2, "commit": "test(a): TestOld is TestNew", "go": [entry]}))
        self.commit("rename")
        return self.run_testlist(base, "HEAD", "--map", "m.json", *flags)

    def test_adapter_a_test_that_stands_alone_before_and_leans_on_another_after_is_refused(self) -> None:
        code, out = self.order_rename(STANDS.format(name="Old"), LEANS.format(name="New"))
        self.assertEqual(code, 2, out)
        self.assertRegex(out.splitlines()[-1], f"^{LEANS_ALONE.format('New', MORE, 'after', 'HEAD')}$")
        self.assertIn("\n    repeat: CGO_ENABLED=0 go test -count=1 -v -run '^TestNew$' ./a\n", out)
        self.assertIn("ready was never set", out)

    def test_adapter_a_test_that_leans_on_another_before_is_refused_naming_that_side(self) -> None:
        code, out = self.order_rename(LEANS.format(name="Old"), STANDS.format(name="New"))
        base = self.git("rev-parse", "HEAD~1").strip()
        self.assertEqual(code, 2, out)
        self.assertRegex(out.splitlines()[-1], f"^{LEANS_ALONE.format('Old', MORE, 'before', base)}$")

    def test_adapter_a_test_that_fails_only_after_another_is_refused_naming_the_seed(self) -> None:
        code, out = self.order_rename(STANDS.format(name="Old"), SPOILED.format(name="New"))
        self.assertEqual(code, 2, out)
        self.assertNotIn("runs alone", out)
        self.assertRegex(
            out.splitlines()[-1],
            rf"^testlist: {CEP}/a: fails shuffled with seed \d+: TestNew: exit 1.*, at the after revision HEAD$",
        )

    def test_adapter_files_that_one_test_leaves_for_another_are_refused(self) -> None:
        # The subtest run before the order runs leaves both files too, in the same worktree and the same folder.
        stands = LEAVES.replace('t.Fatal("no file was left")', "_ = err").replace('"left.txt", os', "os")
        code, out = self.order_rename(stands.format(name="Old"), LEAVES.format(name="New"))
        self.assertEqual(code, 2, out)
        self.assertRegex(out.splitlines()[-1], f"^{LEANS_ALONE.format('New', '.*', 'after', 'HEAD')}$")
        self.assertIn("no file was left", out)
        self.assertRegex(out, rf"(?m)^{CEP}/a: its directory changed while .*: a/left\.txt was written$")

    def test_adapter_a_test_that_the_listing_hides_is_refused(self) -> None:
        # Printed before the first name, "Benchmark" makes the listed TestAaa a benchmark at both sides.
        main = '\nfunc TestMain(m *testing.M) {{\n\tos.Stdout.WriteString("Benchmark")\n\tos.Exit(m.Run())\n}}\n'
        hides = STANDS.replace('import "testing"', 'import (\n\t"os"\n\t"testing"\n)') + main
        code, out = self.order_rename(hides.format(name="Old"), hides.format(name="New"))
        base = self.git("rev-parse", "HEAD~1").strip()
        self.assertEqual(code, 2, out)
        self.assertRegex(
            out.splitlines()[-1],
            rf"^testlist: {CEP}/a: runs TestAaa shuffled with seed \d+, and its test listing does not name it, "
            rf"at the before revision {base}$",
        )

    def test_adapter_a_test_file_the_build_leaves_out_is_refused_when_the_commit_changes_it(self) -> None:
        race = {"b/b_test.go": "//go:build race\n\npackage b\n"}
        code, out = self.order_rename(STANDS.format(name="Old"), STANDS.format(name="New"), also=race)
        left_out = "./b: this build leaves out b/b_test.go: no test in it runs"
        self.assertEqual(code, 2, out)
        self.assertEqual(out.splitlines()[0], left_out)
        self.assertEqual(out.splitlines()[-1], f"testlist: {left_out}, at the after revision HEAD")

    def move_into_b(self, also: Mapping[str, str]) -> tuple[int, str]:
        """testlist over a commit moving TestOld from package a to package b, whose test files at the base are
        b/main_test.go, holding only a TestMain, and those of also."""
        self.write("b/b.go", "package b\n")
        self.write("b/main_test.go", MAIN_ONLY)
        for path, text in also.items():
            self.write(path, text)
        self.commit("base")
        base = self.git("rev-parse", "HEAD").strip()
        os.remove(os.path.join(self.repo, "a", "a_test.go"))
        cases = '"case one", "case two"'
        self.write("b/b_test.go", CASES_TEST.replace("package a", "package b").format(name="Old", cases=cases))
        move = {"from": "a", "to": "b", "decls": ["a/a.TestOld"]}
        self.write("m.json", json.dumps({"schema": 2, "commit": "test(b): TestOld moves to b", "moves": [move]}))
        self.commit("move")
        return self.run_testlist(base, "HEAD", "--map", "m.json")

    def test_adapter_a_test_file_that_holds_no_test_is_built_where_no_test_of_its_package_runs(self) -> None:
        # At the base, package b runs no test, and the go tool builds its main_test.go all the same.
        self.assertEqual(self.move_into_b({}), (0, "testlist: 2 Go and 1 Python tests equal\n"))

    def test_adapter_a_test_file_the_build_leaves_out_is_refused_where_no_test_of_its_package_runs(self) -> None:
        race = {
            "b/race_test.go": '//go:build race\n\npackage b\n\nimport "testing"\n\nfunc TestRace(t *testing.T) {}\n'
        }
        code, out = self.move_into_b(race)
        left_out = f"{CEP}/b: this build leaves out b/race_test.go: no test in it runs"
        base = self.git("rev-parse", "HEAD~1").strip()
        self.assertEqual(code, 2, out)
        self.assertEqual(out.splitlines()[0], left_out)
        self.assertEqual(out.splitlines()[-1], f"testlist: {left_out}, at the before revision {base}")

    def test_adapter_test_files_that_are_test_data_or_that_the_commit_leaves_alone_are_not_judged(self) -> None:
        self.write("b/b_test.go", "//go:build race\n\npackage b\n")  # in the base commit: the nightly row's to judge
        planted = {"a/testdata/p/p_test.go": "//go:build race\n\npackage p\n"}
        self.assertEqual(
            self.order_rename(STANDS.format(name="Old"), STANDS.format(name="New"), also=planted),
            (0, "testlist: 6 Go and 1 Python tests equal\n"),
        )

    def test_adapter_without_the_runs_no_order_is_run(self) -> None:
        self.assertEqual(
            self.order_rename(LEANS.format(name="Old"), LEANS.format(name="New"), "--no-subtests"),
            (0, "testlist: 6 Go and 1 Python tests equal\n"),
        )

    def test_adapter_timing_entry_left_on_an_old_id_is_named(self) -> None:
        stale = json.dumps(
            {"schema": 1, "go": [{"pkg": "a", "test": "TestOld", "count": 3, "timeout_s": 60}], "py": []}
        )
        self.write("gate/timing.json", stale)
        self.commit("timed")
        self.good = self.git("rev-parse", "HEAD").strip()
        self.go_rename('"case one", "case two"')
        self.assertEqual(
            self.run_testlist(self.good, "HEAD", "--map", "m.json"),
            (1, "testlist: gate/timing.json a.TestOld: no entry after; its tests lose the stress row\n"),
        )

    def test_adapter_python_method_rename_carries_its_inherited_run(self) -> None:
        self.write("gate/x/tests/test_x.py", INHERIT_PY.format(name="test_old"))
        self.commit("inherit")
        self.good = self.git("rev-parse", "HEAD").strip()
        self.write("gate/x/tests/test_x.py", INHERIT_PY.format(name="test_new"))
        entry = {"module": "gate.x.tests.test_x", "object": "Base.test_old", "to": "test_new"}
        self.write("m.json", json.dumps({"schema": 2, "commit": "test(x): test_old is test_new", "py": [entry]}))
        self.commit("rename")
        self.assertEqual(
            self.run_testlist(self.good, "HEAD", "--map", "m.json"), (0, "testlist: 2 Go and 2 Python tests equal\n")
        )

    def test_adapter_several_python_modules_at_once_print_what_one_at_a_time_prints(self) -> None:
        passing = "import unittest\n\n\nclass F(unittest.TestCase):\n    def test_f(self):\n        pass\n"
        before = {
            "gate/x/tests/test_x.py": INHERIT_PY.format(name="test_old"),
            "gate/x/tests/test_a.py": SUBTEST_PY,
            "gate/x/tests/test_b.py": PY_TEST,
            "gate/x/tests/test_f.py": passing,
        }
        for name, text in before.items():
            self.write(name, text)
        self.commit("several")
        base = self.git("rev-parse", "HEAD").strip()
        # The commit renames test_old and changes every module, so each runs at both sides; test_f fails after it.
        after = {
            **{name: text + "\n# changed\n" for name, text in before.items()},
            "gate/x/tests/test_f.py": FAIL_MODULE,
        }
        after["gate/x/tests/test_x.py"] = INHERIT_PY.format(name="test_new")
        for name, text in after.items():
            self.write(name, text)
        entry = {"module": "gate.x.tests.test_x", "object": "Base.test_old", "to": "test_new"}
        self.write("m.json", json.dumps({"schema": 2, "commit": "test(x): test_old is test_new", "py": [entry]}))
        self.commit("rename")
        printed = {jobs: self.run_testlist(base, "HEAD", "--map", "m.json", "--jobs", jobs) for jobs in ("1", "4")}
        self.assertEqual(printed["1"], (2, "testlist: py:gate.x.tests.test_f.F.test_f did not pass at HEAD\n"))
        self.assertEqual(printed["4"], printed["1"])

    def data_change(self, data: str, before: str, after: str) -> tuple[int, str]:
        """testlist over a Go rename commit that also changes the data file data from before to after; test_x reads
        gate/x/tests/cases.json and passes while its ok is true, and the commit leaves test_x and its imports alone."""
        self.write("gate/x/tests/test_x.py", READS_PY)
        self.write("gate/x/tests/cases.json", '{"ok": true}')
        self.write(data, before)
        self.commit("reads")
        base = self.git("rev-parse", "HEAD").strip()
        self.write(data, after)
        self.go_rename('"case one", "case two"')
        return self.run_testlist(base, "HEAD", "--map", "m.json")

    def test_adapter_a_data_file_the_commit_changes_runs_each_test_that_reads_it(self) -> None:
        self.assertEqual(
            self.data_change("gate/x/tests/cases.json", '{"ok": true}', '{"ok": false}'),
            (2, "testlist: py:gate.x.tests.test_x.X.test_one did not pass at HEAD\n"),
        )

    def test_adapter_a_data_file_that_no_test_reads_leaves_the_lists_equal(self) -> None:
        self.assertEqual(
            self.data_change("gate/y/notes.json", '{"ok": true}', '{"ok": false}'),
            (0, "testlist: 2 Go and 1 Python tests equal\n"),
        )

    def test_adapter_python_move_with_its_map_exits_0(self) -> None:
        self.git("mv", "gate/x/tests/test_x.py", "gate/x/tests/test_y.py")
        self.write(
            "m.json",
            json.dumps(
                {
                    "schema": 2,
                    "commit": "test(x): test_x is test_y",
                    "files": [{"from": "gate/x/tests/test_x.py", "to": "gate/x/tests/test_y.py"}],
                }
            ),
        )
        self.commit("move")
        self.assertEqual(
            self.run_testlist(self.good, "HEAD", "--map", "m.json"), (0, "testlist: 2 Go and 1 Python tests equal\n")
        )


STOP = "gate.runner.tests.test_stop_children"
EX = f"go:{CEP}/internal/expr"
PLAYBACK = f"go:{CEP}/internal/playback"


def _timing(go: list[tuple[str, str]], py: list[str]) -> str:
    return json.dumps(
        {
            "schema": 1,
            "go": [{"pkg": p, "test": t, "count": 3, "timeout_s": 60} for p, t in go],
            "py": [{"id": i, "runs": 20} for i in py],
        }
    )


def _nets(*nets: dict[str, str]) -> str:
    return json.dumps({"schema": 1, "nets": list(nets), "retired": []})


def _coarse(maps: list[rename_map.RenameMap], before: tuple[str, list[str]], after: tuple[str, list[str]]) -> list[str]:
    idmap = testlist.id_map_of([(f"m{i}.json", m) for i, m in enumerate(maps)], before[1], before_rev="B")
    b = testlist.expand_entries(before[0], _nets(), before[1], {})
    a = testlist.expand_entries(after[0], _nets(), after[1], {})
    return testlist.timing_findings(b, a, idmap)


class CoarseIds(unittest.TestCase):
    def test_entries_expand_to_the_tests_they_select(self) -> None:
        ids = [f"py:{STOP}.StressHarness.test_a", f"py:{STOP}.Other.test_b", f"py:{STOP}x.Y.test_c", f"{EX}.TestA"]
        nets = _nets(
            {"id": "G1", "test": "TestA", "pkg": "internal/expr"},
            {"id": "G2", "test": "TestA", "subtest": "a b", "pkg": "internal/expr"},
            {"id": "G3", "py": f"{STOP}.Other.test_b"},
        )
        subtests = {f"{EX}.TestA": ["a_b", "a_b/deep", "a_bc", "c"]}
        got = testlist.expand_entries(
            _timing([("internal/expr", "TestA"), ("internal/expr", "TestGone")], [STOP]), nets, ids, subtests
        )
        self.assertEqual(
            got,
            {
                "timing:go:internal/expr.TestA": frozenset({f"{EX}.TestA"}),
                "timing:go:internal/expr.TestGone": frozenset(),
                f"timing:py:{STOP}": frozenset({f"py:{STOP}.StressHarness.test_a", f"py:{STOP}.Other.test_b"}),
                "nets:G1": frozenset({f"{EX}.TestA"}),
                "nets:G2": frozenset({f"{EX}.TestA/a_b", f"{EX}.TestA/a_b/deep"}),
                "nets:G3": frozenset({f"py:{STOP}.Other.test_b"}),
            },
        )

    def test_class_moved_out_of_a_timing_module_id_is_named(self) -> None:
        move = {"from": STOP, "to": "gate.runner.tests.test_stress_harness", "decls": ["StressHarness"]}
        before = [f"py:{STOP}.StressHarness.test_a", f"py:{STOP}.Other.test_b"]
        after = ["py:gate.runner.tests.test_stress_harness.StressHarness.test_a", f"py:{STOP}.Other.test_b"]
        self.assertEqual(
            _coarse([_map(moves=[move])], (_timing([], [STOP]), before), (_timing([], [STOP]), after)),
            [
                f"testlist: gate/timing.json {STOP}: selects 1 tests after, not the 2 mapped from before: "
                "- py:gate.runner.tests.test_stress_harness.StressHarness.test_a"
            ],
        )

    def test_timing_module_id_renamed_with_its_module_is_equal(self) -> None:
        m = _map(files=[{"from": "gate/runner/tests/test_stop_children.py", "to": "gate/runner/tests/test_stops.py"}])
        before, after = [f"py:{STOP}.X.test_a"], ["py:gate.runner.tests.test_stops.X.test_a"]
        self.assertEqual(
            _coarse([m], (_timing([], [STOP]), before), (_timing([], ["gate.runner.tests.test_stops"]), after)), []
        )

    def test_timing_entry_dropped_is_named(self) -> None:
        before = [f"py:{STOP}.X.test_a"]
        self.assertEqual(
            _coarse([], (_timing([], [STOP]), before), (_timing([], []), before)),
            [f"testlist: gate/timing.json {STOP}: no entry after; its tests lose the stress row"],
        )

    def test_timing_entry_deleted_with_the_only_test_it_names_is_equal(self) -> None:
        gone = f"{PLAYBACK}.TestIngestFlagDeclaredStream"
        m = _map(removed=[{"id": gone, "what": "test", "proof": {"covered": "unchanged"}}])
        before, after = [gone, f"{PLAYBACK}.TestKept"], [f"{PLAYBACK}.TestKept"]
        timed = _timing([("internal/playback", "TestIngestFlagDeclaredStream")], [])
        self.assertEqual(_coarse([m], (timed, before), (_timing([], []), after)), [])

    def test_timing_entry_deleted_with_every_inherited_run_it_names_is_equal(self) -> None:
        split = {
            "from": "gate.runner.tests.test_vulns_row",
            "to": "gate.runner.tests.support_vulns",
            "decls": [],
            "copies": [{"from": "gate.runner.tests.test_vulns_row:Scan", "to": "gate.runner.tests.support_vulns:Scan"}],
            "split": ["Scan"],
        }
        runs = [f"{VULNS}.Exempt.test_a_scan", f"{VULNS}.Exempt.test_b_scan"]
        m = _map(moves=[split], removed=[{"id": i, "what": "inherited-run", "proof": PLANTS} for i in runs])
        before, after = [*runs, f"{VULNS}.Scan.test_a_scan"], [f"{VULNS}.Scan.test_a_scan"]
        timed = _timing([], [f"{VULNS.removeprefix('py:')}.Exempt"])
        self.assertEqual(_coarse([m], (timed, before), (_timing([], []), after)), [])

    def test_timing_entry_kept_on_its_removed_test_is_the_load_rows_finding(self) -> None:
        # The kept entry selects no test after: testlist has nothing to say, and the nightly load row
        # (gate/bench/load.py) is red on "<entry>: selects no test", as the stress row is on a Python entry.
        gone = f"{PLAYBACK}.TestIngestFlagDeclaredStream"
        m = _map(removed=[{"id": gone, "what": "test", "proof": {"covered": "unchanged"}}])
        before, after = [gone, f"{PLAYBACK}.TestKept"], [f"{PLAYBACK}.TestKept"]
        timed = _timing([("internal/playback", "TestIngestFlagDeclaredStream")], [])
        self.assertEqual(_coarse([m], (timed, before), (timed, after)), [])

    def test_timing_entry_deleted_while_it_names_a_kept_test_is_named(self) -> None:
        m = _map(removed=[{"id": f"py:{STOP}.X.test_a", "what": "test", "proof": {"covered": "unchanged"}}])
        before, after = [f"py:{STOP}.X.test_a", f"py:{STOP}.X.test_b"], [f"py:{STOP}.X.test_b"]
        self.assertEqual(
            _coarse([m], (_timing([], [STOP]), before), (_timing([], []), after)),
            [f"testlist: gate/timing.json {STOP}: no entry after; its tests lose the stress row"],
        )
        renamed = _map(py=[{"module": STOP, "object": "X.test_b", "to": "test_c"}])
        self.assertEqual(
            _coarse(
                [renamed],
                (_timing([], [f"{STOP}.X.test_b"]), before),
                (_timing([], []), [*after, f"py:{STOP}.X.test_c"]),
            ),
            [f"testlist: gate/timing.json {STOP}.X.test_b: no entry after; its tests lose the stress row"],
        )

    def test_split_of_a_timed_test_keeping_its_old_id_is_named(self) -> None:
        m = _map(changed=[_changed(f"{EX}.TestA", [f"{EX}.TestA", f"{EX}.TestA2"]), _changed(f"{EX}.TestA2")])
        before, after = [f"{EX}.TestA"], [f"{EX}.TestA", f"{EX}.TestA2"]
        timed = _timing([("internal/expr", "TestA")], [])
        self.assertEqual(
            _coarse([m], (timed, before), (timed, after)),
            [
                f"testlist: gate/timing.json internal/expr.TestA: selects 1 tests after, not the 2 mapped from before: "
                f"- {EX}.TestA2"
            ],
        )

    def test_split_with_every_successor_timed_passes(self) -> None:
        m = _map(changed=[_changed(f"{EX}.TestA", [f"{EX}.TestA", f"{EX}.TestA2"]), _changed(f"{EX}.TestA2")])
        before, after = [f"{EX}.TestA"], [f"{EX}.TestA", f"{EX}.TestA2"]
        both = _timing([("internal/expr", "TestA"), ("internal/expr", "TestA2")], [])
        self.assertEqual(_coarse([m], (_timing([("internal/expr", "TestA")], []), before), (both, after)), [])

    def test_net_judged_from_the_before_side_while_stale_is_equal(self) -> None:
        m = _map(go=[_go("internal/expr", "TestOld", "TestNew")])
        idmap = testlist.id_map_of([("m.json", m)], [f"{EX}.TestOld"], before_rev="B")
        nets = _nets({"id": "G1", "test": "TestOld", "pkg": "internal/expr"})
        before = testlist.expand_entries(_timing([], []), nets, [f"{EX}.TestOld"], {})
        self.assertEqual(testlist.nets_findings(before, [f"{EX}.TestNew"], idmap), [])

    def test_net_target_gone_after_the_map_is_named(self) -> None:
        removed = {"id": f"{EX}.TestOld", "what": "test", "proof": {"covered": "unchanged"}}
        idmap = testlist.id_map_of([("m.json", _map(removed=[removed]))], [f"{EX}.TestOld"], before_rev="B")
        nets = _nets({"id": "G1", "test": "TestOld", "pkg": "internal/expr"})
        before = testlist.expand_entries(_timing([], []), nets, [f"{EX}.TestOld"], {})
        self.assertEqual(
            testlist.nets_findings(before, [], idmap),
            [f"testlist: gate/nets.json G1: {EX}.TestOld selects no test after the map"],
        )

    def test_net_on_a_split_old_id_mapped_to_its_successors_is_equal(self) -> None:
        m = _map(
            changed=[
                _changed(f"{EX}.TestA", [f"{EX}.TestA1", f"{EX}.TestA2"]),
                _changed(f"{EX}.TestA1"),
                _changed(f"{EX}.TestA2"),
            ]
        )
        idmap = testlist.id_map_of([("m.json", m)], [f"{EX}.TestA"], before_rev="B")
        nets = _nets(
            {"id": "G1", "test": "TestA", "pkg": "internal/expr"},
            {"id": "G2", "test": "TestA", "subtest": "case", "pkg": "internal/expr"},
        )
        before = testlist.expand_entries(_timing([], []), nets, [f"{EX}.TestA"], {f"{EX}.TestA": ["case"]})
        after = [f"{EX}.TestA1", f"{EX}.TestA2", f"{EX}.TestA2/case"]
        self.assertEqual(testlist.nets_findings(before, after, idmap), [])
