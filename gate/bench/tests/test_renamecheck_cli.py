"""The Python rename proof's command line: `renamecheck.py <map.json> <before-rev> [<after-rev>]` run on temporary git
repositories, each test its own, with the repo as the working directory. The expected lines are the proof's texts with
the prefix "renamecheck: ", written by hand."""

import faulthandler
import json
import os
import runpy
import sys
import tempfile
import unittest
from unittest import mock

from gate.bench import gorun, renamecheck
from gate.bench.tests.support import (
    GIT_TIMEOUT_S,
    RENAMECHECK_GIT_ENV,
    RENAMECHECK_MAP_PATH,
    RENAMECHECK_TIMEOUT_S,
    RENAMECHECK_TOOL,
)

CEILING_S = 60.0
MODULE = "gate/canary/a.py"
WORKFLOW = "conf/ci.yml"
PAIR = "def first():\n    return 1\n\n\ndef second():\n    return 2\n\n\ndef use():\n    return first() - second()\n"
RENAMED = PAIR.replace("first", "third")
RENAME_MAP = {
    "schema": 1,
    "commit": "refactor: names",
    "py": [{"module": "gate.canary.a", "object": "first", "to": "third"}],
}
# A registry of no rows: a schema-2 proof reads the rows and floors at both sides, so a tree it judges holds one.
NO_ROWS_REGISTRY = {"gate/registry.json": '{"schema": 1, "rows": []}\n'}


class RepoCase(unittest.TestCase):
    """A temporary git repository per test, and the tool run in it."""

    def setUp(self) -> None:
        faulthandler.dump_traceback_later(CEILING_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        tmp = tempfile.TemporaryDirectory(prefix="renamecheck-cli-")
        self.addCleanup(tmp.cleanup)
        self.repo = tmp.name
        self.git("init", "-q", "-b", "main")

    def git(self, *args: str) -> str:
        result = gorun.run(["git", *args], cwd=self.repo, env=RENAMECHECK_GIT_ENV, timeout_s=GIT_TIMEOUT_S)
        self.assertEqual((result.exit, result.timed_out), (0, False), result.stderr)
        return result.stdout

    def write(self, files: dict[str, str]) -> None:
        for path, text in files.items():
            os.makedirs(os.path.join(self.repo, os.path.dirname(path)), exist_ok=True)
            with open(os.path.join(self.repo, path), "w", encoding="utf-8") as f:
                f.write(text)

    def commit(self, files: dict[str, str]) -> str:
        """Write files (relative path → text), commit every change, and return the commit's hash."""
        self.write(files)
        self.git("add", "-A")
        self.git("commit", "-q", "--allow-empty", "-m", "change")
        return self.git("rev-parse", "HEAD").strip()

    def run_tool(self, *args: str) -> gorun.Result:
        result = gorun.run(
            [sys.executable, "-I", "-B", RENAMECHECK_TOOL, *args],
            cwd=self.repo,
            env=RENAMECHECK_GIT_ENV,
            timeout_s=RENAMECHECK_TIMEOUT_S,
        )
        self.assertFalse(result.timed_out)
        return result


class CommandLineTest(RepoCase):
    """Each test builds a repo of two commits and runs the tool on them."""

    def test_cli_consistent_rename_exit_0(self) -> None:
        before = self.commit({MODULE: PAIR, "docs/x.md": "first\n"})
        after = self.commit({MODULE: RENAMED, "docs/x.md": "third\n", RENAMECHECK_MAP_PATH: json.dumps(RENAME_MAP)})
        result = self.run_tool(RENAMECHECK_MAP_PATH, before, after)
        self.assertEqual(
            (result.exit, result.stdout),
            (
                0,
                "renamecheck: distinctive: first\n"
                "renamecheck: read by the reviewers: docs/x.md\n"
                "renamecheck: 1 modules, 3 statements equal; 1 objects renamed (0 linked)\n",
            ),
            result.stderr,
        )

    def test_cli_member_rename_exit_0(self) -> None:
        """A member rename, whose rules compare Binding objects made by several modules: they must be one class."""
        box = "class Box:\n    def {m}(self):\n        return 1\n\n\ndef use():\n    return Box().{m}()\n"
        member_map = dict(RENAME_MAP, py=[{"module": "gate.canary.a", "object": "Box.first", "to": "third"}])
        before = self.commit({MODULE: box.format(m="first")})
        after = self.commit({MODULE: box.format(m="third"), RENAMECHECK_MAP_PATH: json.dumps(member_map)})
        result = self.run_tool(RENAMECHECK_MAP_PATH, before, after)
        self.assertEqual(
            (result.exit, result.stdout),
            (
                0,
                # Box().first is an unresolved ?.first: another use of the spelling
                "renamecheck: scoped: first (1 other uses)\n"
                "renamecheck: 1 modules, 2 statements equal; 1 objects renamed (0 linked)\n",
            ),
            result.stderr,
        )

    def test_cli_test_method_rename_beside_a_format_shape_exit_0(self) -> None:
        """A tree that builds source text by str.format(**…) on a module-level string (as
        gate/bench/tests/test_rename_scopes.py does) builds no member: a test method's rename is compared."""
        shape = (
            'SHAPE = (\n    "def {a}():\\n"\n    "    return {b}\\n"\n)\nNAMES = {"a": "a", "b": "b"}\n\n\n'
            "def gen(**names):\n    spelled = NAMES | names\n    return SHAPE.format(**spelled)\n\n\n"
            "def scope(**names):\n    return SHAPE.format(**(NAMES | names))\n"
        )
        case = (
            "import unittest\n\n\nclass BoxTest(unittest.TestCase):\n    def {m}(self):\n        self.assertTrue(1)\n"
        )
        test_box = "gate/canary/tests/test_box.py"
        map_path = "docs/sprints/s1-1c-13-renames/TR-1.json"
        rmap = {
            "schema": 2,
            "commit": "test: a name",
            "py": [{"module": "gate.canary.tests.test_box", "object": "BoxTest.test_first", "to": "test_third"}],
        }
        before = self.commit({test_box: case.format(m="test_first"), "gate/canary/shape.py": shape, **NO_ROWS_REGISTRY})
        after = self.commit({test_box: case.format(m="test_third"), map_path: json.dumps(rmap) + "\n"})
        result = self.run_tool(map_path, before, after)
        self.assertEqual((result.exit, result.stderr), (0, ""), result.stdout)
        self.assertTrue(result.stdout.endswith(" 1 objects renamed (0 linked)\n"), result.stdout)

    def test_cli_rename_beside_a_generic_function_and_class_exit_0(self) -> None:
        """A module holding a PEP 695 generic def and class (as gate/wait.py does) is compared, never an internal
        error."""
        generic = (
            "\n\ndef until[T](state: str, make: T) -> T:\n    first()\n    return make\n\n\nclass Box[T]:\n    v: T\n"
        )
        before = self.commit({MODULE: PAIR + generic})
        after = self.commit(
            {MODULE: (PAIR + generic).replace("first", "third"), RENAMECHECK_MAP_PATH: json.dumps(RENAME_MAP)}
        )
        result = self.run_tool(RENAMECHECK_MAP_PATH, before, after)
        self.assertEqual((result.exit, result.stderr), (0, ""), result.stdout)
        self.assertTrue(result.stdout.endswith(" 1 objects renamed (0 linked)\n"), result.stdout)

    def test_cli_old_name_left_in_a_string_exit_2(self) -> None:
        """The string rule matches references made by the rule modules against this module's bindings."""
        label = '\n\nLABEL = "first"\n'  # line 13 of the module: PAIR's 10 lines, then two blank ones
        before = self.commit({MODULE: PAIR + label})
        after = self.commit({MODULE: RENAMED + label, RENAMECHECK_MAP_PATH: json.dumps(RENAME_MAP)})
        result = self.run_tool(RENAMECHECK_MAP_PATH, before, after)
        self.assertEqual(
            (result.exit, result.stdout),
            (
                2,
                'renamecheck: py[0]: gate.canary.a:first: "first" is spelled in a string at gate/canary/a.py:13; '
                "list it in literals or kept\nrenamecheck: refused\n",
            ),
            result.stderr,
        )

    def test_cli_work_tree_after_side_exit_0(self) -> None:
        before = self.commit({MODULE: PAIR})
        for path, text in ((MODULE, RENAMED), (RENAMECHECK_MAP_PATH, json.dumps(RENAME_MAP))):
            os.makedirs(os.path.join(self.repo, os.path.dirname(path)), exist_ok=True)
            with open(os.path.join(self.repo, path), "w", encoding="utf-8") as f:
                f.write(text)
        result = self.run_tool(RENAMECHECK_MAP_PATH, before)
        self.assertEqual(
            (result.exit, result.stdout),
            (
                0,
                "renamecheck: distinctive: first\n"
                "renamecheck: 1 modules, 3 statements equal; 1 objects renamed (0 linked)\n",
            ),
            result.stderr,
        )

    def test_cli_dotted_name_left_in_unchanged_yaml_exit_2(self) -> None:
        """The leftover scan reads every tracked text file at the after side, a file the commit leaves alone too."""
        before = self.commit({MODULE: PAIR, WORKFLOW: 'run: "gate.canary.a.first"\n'})
        after = self.commit({MODULE: RENAMED, RENAMECHECK_MAP_PATH: json.dumps(RENAME_MAP)})
        result = self.run_tool(RENAMECHECK_MAP_PATH, before, after)
        self.assertEqual(
            (result.exit, result.stdout),
            (2, 'renamecheck: leftover conf/ci.yml:1: "gate.canary.a.first" (qualified)\nrenamecheck: refused\n'),
            result.stderr,
        )

    def test_cli_dotted_name_updated_in_yaml_exit_0(self) -> None:
        literal = {"file": WORKFLOW, "line": 1, "from": "gate.canary.a.first", "to": "gate.canary.a.third"}
        before = self.commit({MODULE: PAIR, WORKFLOW: 'run: "gate.canary.a.first"\n'})
        after = self.commit(
            {
                MODULE: RENAMED,
                WORKFLOW: 'run: "gate.canary.a.third"\n',
                RENAMECHECK_MAP_PATH: json.dumps(dict(RENAME_MAP, literals=[literal])),
            }
        )
        result = self.run_tool(RENAMECHECK_MAP_PATH, before, after)
        self.assertEqual(
            (result.exit, result.stdout),
            (
                0,
                "renamecheck: distinctive: first\n"
                "renamecheck: 1 modules, 3 statements equal; 1 objects renamed (0 linked)\n",
            ),
            result.stderr,
        )

    def test_cli_behaviour_change_exit_1(self) -> None:
        before = self.commit({MODULE: PAIR})
        changed = RENAMED.replace("return 1", "return 9")
        after = self.commit({MODULE: changed, RENAMECHECK_MAP_PATH: json.dumps(RENAME_MAP)})
        result = self.run_tool(RENAMECHECK_MAP_PATH, before, after)
        self.assertEqual(
            (result.exit, result.stdout), (1, "renamecheck: gate.canary.a: third differs\n"), result.stderr
        )

    MODE_TEXT = "renamecheck: {}: its mode changed ({} → {}); a rename never changes one\n"

    def test_cli_exec_bit_changed_exit_2(self) -> None:
        self.write({MODULE: PAIR, "docs/x.md": "text\n", "run.sh": "true\n"})
        os.chmod(os.path.join(self.repo, "run.sh"), 0o755)
        before = self.commit({})
        self.write({MODULE: RENAMED, RENAMECHECK_MAP_PATH: json.dumps(RENAME_MAP)})
        for path, bits in ((MODULE, 0o755), ("docs/x.md", 0o755), ("run.sh", 0o644)):
            os.chmod(os.path.join(self.repo, path), bits)
        expected = (
            self.MODE_TEXT.format("docs/x.md", "100644", "100755")
            + self.MODE_TEXT.format(MODULE, "100644", "100755")
            + self.MODE_TEXT.format("run.sh", "100755", "100644")
            + "renamecheck: refused\n"
        )
        for revisions in ((before,), (before, self.commit({}))):
            with self.subTest(revisions=len(revisions)):
                result = self.run_tool(RENAMECHECK_MAP_PATH, *revisions)
                self.assertEqual((result.exit, result.stdout), (2, expected), result.stderr)

    def test_cli_file_turned_into_a_symlink_exit_2(self) -> None:
        other = "gate/canary/b.py"
        before = self.commit({MODULE: PAIR, other: "X = 1\n"})
        self.write({MODULE: RENAMED, RENAMECHECK_MAP_PATH: json.dumps(RENAME_MAP)})
        os.remove(os.path.join(self.repo, other))
        os.symlink("a.py", os.path.join(self.repo, other))
        expected = self.MODE_TEXT.format(other, "100644", "120000") + "renamecheck: refused\n"
        for revisions in ((before,), (before, self.commit({}))):
            with self.subTest(revisions=len(revisions)):
                result = self.run_tool(RENAMECHECK_MAP_PATH, *revisions)
                self.assertEqual((result.exit, result.stdout), (2, expected), result.stderr)

    def test_cli_added_and_deleted_files_keep_their_verdict(self) -> None:
        before = self.commit({MODULE: PAIR, "gate/canary/b.py": "X = 1\n"})
        self.write({MODULE: RENAMED, RENAMECHECK_MAP_PATH: json.dumps(RENAME_MAP), "gate/canary/c.py": "Y = 1\n"})
        os.remove(os.path.join(self.repo, "gate/canary/b.py"))
        os.chmod(os.path.join(self.repo, "gate/canary/c.py"), 0o755)
        result = self.run_tool(RENAMECHECK_MAP_PATH, before, self.commit({}))
        unpaired = "renamecheck: gate/canary/{}.py is added or deleted and no files or packages entry pairs it\n"
        expected = unpaired.format("b") + unpaired.format("c") + "renamecheck: refused\n"
        self.assertEqual((result.exit, result.stdout), (2, expected), result.stderr)

    def test_cli_map_not_in_commit_exit_2(self) -> None:
        before = self.commit({MODULE: PAIR, RENAMECHECK_MAP_PATH: json.dumps(RENAME_MAP)})
        after = self.commit({MODULE: RENAMED})
        result = self.run_tool(RENAMECHECK_MAP_PATH, before, after)
        self.assertEqual(
            (result.exit, result.stdout),
            (2, "renamecheck: the map is not in the commit\nrenamecheck: refused\n"),
            result.stderr,
        )

    def test_cli_refusal_exit_2(self) -> None:
        before = self.commit({MODULE: PAIR, "internal/event/skip.go": "package event\n"})
        after = self.commit(
            {
                MODULE: RENAMED,
                "internal/event/skip.go": "package event // first\n",
                RENAMECHECK_MAP_PATH: json.dumps(RENAME_MAP),
            }
        )
        result = self.run_tool(RENAMECHECK_MAP_PATH, before, after)
        self.assertEqual(
            (result.exit, result.stdout),
            (2, "renamecheck: internal/event/skip.go: a Python map cannot change it\nrenamecheck: refused\n"),
            result.stderr,
        )

    def test_cli_usage_exit_2(self) -> None:
        result = self.run_tool(RENAMECHECK_MAP_PATH)
        self.assertEqual(
            (result.exit, result.stdout, result.stderr),
            (2, "", "usage: renamecheck.py <map.json> <before-rev> [<after-rev>]\n"),
        )

    def test_cli_unknown_revision_exit_2(self) -> None:
        self.commit({MODULE: PAIR})
        result = self.run_tool(RENAMECHECK_MAP_PATH, "no-such-revision", "HEAD")
        self.assertEqual((result.exit, result.stdout), (2, ""))
        self.assertTrue(result.stderr.startswith("renamecheck: git rev-parse"), result.stderr)


WORK = "gate/x/work.py"
WORK_TEST = "gate/x/tests/test_work.py"
WORK_TEXT = "def first():\n    return 1\n"
WORK_TEST_TEXT = (
    "import unittest\n\nfrom gate.x import work\n\n\nclass WorkTest(unittest.TestCase):\n"
    "    def test_value(self):\n        self.assertEqual(work.first(), 1)\n"
)
WORK_MAP = {
    "schema": 1,
    "commit": "refactor: names",
    "py": [{"module": "gate.x.work", "object": "first", "to": "third"}],
}
WORK_PACKAGES = {"gate/__init__.py": "", "gate/x/__init__.py": "", "gate/x/tests/__init__.py": ""}


class FollowingTestCommandLineTest(RepoCase):
    """A rename the test that calls it follows: gate.x.work's first becomes third, and test_work's call to it with it.
    The commit passes when the test only follows the rename, and names the test's class when its expected value
    changes too, a change the map does not list."""

    def commit_rename(self, test_text: str) -> gorun.Result:
        before = self.commit({**WORK_PACKAGES, WORK: WORK_TEXT, WORK_TEST: WORK_TEST_TEXT})
        after = self.commit(
            {
                WORK: WORK_TEXT.replace("first", "third"),
                WORK_TEST: test_text.replace("work.first", "work.third"),
                RENAMECHECK_MAP_PATH: json.dumps(WORK_MAP) + "\n",
            }
        )
        return self.run_tool(RENAMECHECK_MAP_PATH, before, after)

    def test_cli_rename_its_test_follows_exit_0(self) -> None:
        result = self.commit_rename(WORK_TEST_TEXT)
        # two modules compared, the work module's one statement and the test module's three, one object renamed
        want = (
            "renamecheck: distinctive: first\n"
            "renamecheck: 2 modules, 4 statements equal; 1 objects renamed (0 linked)\n"
        )
        self.assertEqual((result.exit, result.stdout, result.stderr), (0, want, ""))

    def test_cli_test_changed_beside_the_rename_names_its_class_exit_1(self) -> None:
        result = self.commit_rename(WORK_TEST_TEXT.replace("work.first(), 1)", "work.first(), 2)"))
        want = "renamecheck: gate.x.tests.test_work: WorkTest differs\n"
        self.assertEqual((result.exit, result.stdout, result.stderr), (1, want, ""))


class PackageImportTest(unittest.TestCase):
    """The script's __main__ block hands the command line to the package module's main (gate.bench.renamecheck), never
    to the __main__ copy's own: the rule modules import the package module, so only its Binding class is theirs."""

    def test_script_delegates_to_package_main(self) -> None:
        calls: list[list[str]] = []

        def package_main(argv: list[str]) -> int:
            calls.append(list(argv))
            return 7

        # Four arguments: a __main__ copy's own main would print the usage and touch no repository.
        argv = [RENAMECHECK_TOOL, RENAMECHECK_MAP_PATH, "HEAD~1", "HEAD", "extra"]
        with (
            mock.patch.object(renamecheck, "main", package_main),
            mock.patch.object(sys, "argv", argv),
            mock.patch.object(sys, "path", list(sys.path)),
            self.assertRaises(SystemExit) as stopped,
        ):
            runpy.run_path(RENAMECHECK_TOOL, run_name="__main__")
        self.assertEqual((calls, stopped.exception.code), ([[RENAMECHECK_MAP_PATH, "HEAD~1", "HEAD", "extra"]], 7))


if __name__ == "__main__":
    unittest.main()


TEST_A = "gate/zz/tests/test_a.py"
TEST_A_TEXT = "import unittest\n\n\nclass ATest(unittest.TestCase):\n    def test_old(self):\n        pass\n"
PACKAGES = {"gate/__init__.py": "", "gate/zz/__init__.py": "", "gate/zz/tests/__init__.py": ""}
NET = (
    '{{"retired":[],"nets":[{{"id":"G2-1","file":"gate/zz/x.py","find":"a","replace":"b",'
    '"py":"{py}","test":"{go}","expect":"caught"}}]}}\n'
)
OLD_ID, NEW_ID = "gate.zz.tests.test_a.ATest.test_old", "gate.zz.tests.test_a.ATest.test_new"
RENAMED_MAP = {
    "schema": 2,
    "commit": "test: a rename",
    "py": [{"module": "gate.zz.tests.test_a", "object": "ATest.test_old", "to": "test_new"}],
}


class ReanchorCommandLineTest(RepoCase):
    """A re-anchor map end to end: the pairs from the maps committed before it, the Python ids at its after side."""

    def reanchor(self, edits: list[dict[str, str]], nets_after: str) -> gorun.Result:
        self.commit(
            {
                **PACKAGES,
                **NO_ROWS_REGISTRY,
                TEST_A: TEST_A_TEXT,
                "gate/nets.json": NET.format(py=OLD_ID, go="TestA"),
            }
        )
        renamed = TEST_A_TEXT.replace("test_old", "test_new")
        before = self.commit(
            {TEST_A: renamed, "docs/sprints/s1-1c-13-renames/TR-1.json": json.dumps(RENAMED_MAP) + "\n"}
        )
        reanchor = {"schema": 2, "commit": "chore(nets): re-anchor", "edits": edits}
        after = self.commit(
            {"gate/nets.json": nets_after, "docs/sprints/s1-1c-13-renames/X-1.json": json.dumps(reanchor) + "\n"}
        )
        return self.run_tool("docs/sprints/s1-1c-13-renames/X-1.json", before, after)

    def test_reanchor_onto_the_renamed_test_exit_0_with_the_go_field_printed(self) -> None:
        edits = [
            {"file": "gate/nets.json", "net": "G2-1", "field": "py", "from": OLD_ID, "to": NEW_ID},
            {"file": "gate/nets.json", "net": "G2-1", "field": "test", "from": "TestA", "to": "TestB"},
        ]
        result = self.reanchor(edits, NET.format(py=NEW_ID, go="TestB"))
        self.assertEqual(result.exit, 0, result.stdout + result.stderr)
        self.assertIn("renamecheck: re-anchor: net G2-1: test judged by astequal -renames\n", result.stdout)

    def test_reanchor_onto_an_unmapped_test_exit_2(self) -> None:
        other = "gate.zz.tests.test_a.ATest.test_other"
        edits = [{"file": "gate/nets.json", "net": "G2-1", "field": "py", "from": OLD_ID, "to": other}]
        result = self.reanchor(edits, NET.format(py=other, go="TestA"))
        self.assertEqual(result.exit, 2, result.stdout + result.stderr)
        self.assertIn(f"py:{OLD_ID} -> py:{other}", result.stdout)


def _rows_registry(runner: int, pytests: int) -> str:
    command = ["python3.15", "gate/runner/rows/pytests.py"]
    return json.dumps(
        {
            "schema": 1,
            "rows": [
                {
                    "id": "pytests-runner",
                    "command": command,
                    "expected_scope": ["git", ":(glob)gate/runner/tests/test_*.py"],
                    "min_wants": runner,
                },
                {
                    "id": "pytests",
                    "command": command,
                    "expected_scope": ["git", ":(glob)gate/tests/test_*.py"],
                    "min_wants": pytests,
                },
            ],
        },
        indent=2,
    )


def _rows_law(runner: int, pytests: int) -> str:
    instruments = [
        {"id": "pytests-runner", "row": "pytests-runner", "min_wants": runner},
        {"id": "pytests", "row": "pytests", "min_wants": pytests},
    ]
    return json.dumps({"schema": 1, "instruments": instruments}, indent=2)


ROWS_BASE = {
    "gate/runner/tests/test_x.py": "X = 1\n",
    "gate/runner/tests/test_y.py": "Y = 1\n",
    "gate/tests/test_z.py": "Z = 1\n",
    "gate/registry.json": _rows_registry(2, 1),
    "gate/law.json": _rows_law(2, 1),
}
MOVED_FROM = "gate/runner/tests/test_x.py"


class RowsRepoCase(RepoCase):
    """A repository of two pytests rows, and a commit moving gate/runner/tests/test_x.py under a map."""

    def move(self, to: str, rmap: dict, map_path: str, extra: dict[str, str]) -> gorun.Result:
        before = self.commit(ROWS_BASE)
        self.git("rm", "-q", MOVED_FROM)
        after = self.commit({to: "X = 1\n", map_path: json.dumps(rmap) + "\n", **extra})
        return self.run_tool(map_path, before, after)


class RunnerRowsCommandLineTest(RowsRepoCase):
    """The rows that run a moved module and the exact floors (the design note's §3.7), end to end."""

    def test_a_module_moved_out_of_every_pytests_row_is_unequal(self) -> None:
        to = "gate/other/test_x.py"
        rmap = {"schema": 2, "commit": "test: a move", "files": [{"from": MOVED_FROM, "to": to}]}
        result = self.move(to, rmap, "docs/sprints/s1-1c-13-renames/TR-1.json", {})
        self.assertEqual(result.exit, 1, result.stdout + result.stderr)
        self.assertIn(f"renamecheck: rows {MOVED_FROM} -> {to}: before [pytests]; after []\n", result.stdout)
        self.assertIn(
            "renamecheck: floors: pytests-runner: its scope lists 2 files before and 1 after, and no edit moves its "
            "min_wants\n",
            result.stdout,
        )

    def test_modules_swapped_between_rows_are_equal_and_print_their_rows(self) -> None:
        to, back, back_to = "gate/tests/test_x.py", "gate/tests/test_z.py", "gate/runner/tests/test_z.py"
        rmap = {
            "schema": 2,
            "commit": "test: a swap",
            "files": [{"from": MOVED_FROM, "to": to}, {"from": back, "to": back_to}],
        }
        before = self.commit(ROWS_BASE)
        self.git("rm", "-q", MOVED_FROM, back)
        map_path = "docs/sprints/s1-1c-13-renames/TR-1.json"
        after = self.commit({to: "X = 1\n", back_to: "Z = 1\n", map_path: json.dumps(rmap) + "\n"})
        result = self.run_tool(map_path, before, after)
        self.assertEqual(result.exit, 0, result.stdout + result.stderr)
        self.assertIn(f"renamecheck: rows {MOVED_FROM} -> {to}: pytests: pytests-runner -> pytests\n", result.stdout)
        self.assertIn(f"renamecheck: rows {back} -> {back_to}: pytests: pytests -> pytests-runner\n", result.stdout)

    def test_a_copy_into_a_new_support_module_is_equal(self) -> None:
        """A support module a copy creates is no moved test module: no pytests row runs it, by design, so its rows are
        not compared with the test module's; the floors still count the files."""
        helper = "def helper(case, x):\n    case.assertEqual(x, 1)\n"
        test_x = (
            '"""Tests of x."""\n\nimport unittest\n\n\n' + helper + "\n\n"
            "class XTest(unittest.TestCase):\n    def test_x(self):\n        helper(self, 1)\n"
        )
        support = "gate/runner/tests/support_x.py"
        rmap = {
            "schema": 2,
            "commit": "test: a copy",
            "moves": [
                {
                    "from": "gate.runner.tests.test_x",
                    "to": "gate.runner.tests.support_x",
                    "decls": [],
                    "copies": [{"from": "gate.runner.tests.test_x:helper", "to": "gate.runner.tests.support_x:helper"}],
                }
            ],
        }
        map_path = "docs/sprints/s1-1c-13-renames/TR-1.json"
        before = self.commit({**ROWS_BASE, MOVED_FROM: test_x})
        after = self.commit(
            {support: '"""Helpers of the x tests."""\n\n\n' + helper, map_path: json.dumps(rmap) + "\n"}
        )
        result = self.run_tool(map_path, before, after)
        self.assertEqual((result.exit, result.stderr), (0, ""), result.stdout)
        self.assertNotIn("renamecheck: rows ", result.stdout)
        self.assertNotIn("renamecheck: floors", result.stdout)

    def test_a_schema_1_map_prints_no_rows_line(self) -> None:
        to = "gate/other/test_x.py"
        rmap = {"schema": 1, "commit": "test: a move", "files": [{"from": MOVED_FROM, "to": to}]}
        result = self.move(to, rmap, "docs/sprints/s1-1c-12-renames/TP-1.json", {})
        self.assertEqual(result.exit, 0, result.stdout + result.stderr)
        self.assertNotIn("renamecheck: rows ", result.stdout)
        self.assertNotIn("renamecheck: floors", result.stdout)


class EncodingCommandLineTest(RowsRepoCase):
    """The proof reads every file as UTF-8, and Python reads a file that names another encoding as that one."""

    TEXT = (
        "# -*- coding: {} -*-\nimport unittest\n\n\nclass XTest(unittest.TestCase):\n    def test_one(self):\n"
        "        self.assertTrue({})\n\n    def test_two(self):\n        self.assertEqual(chr(233), '{}')\n"
    )

    def judged(self, before: bytes, after: bytes) -> gorun.Result:
        """The verdict on a change of test_x.py under a map that lists XTest.test_one alone."""
        changed = {
            "id": "py:gate.runner.tests.test_x.XTest.test_one",
            "finding": "G8-1",
            "proof": {"plants": ["docs/sprints/s1-1c-13-plants/TR-1.json"]},
        }
        map_path = "docs/sprints/s1-1c-13-renames/TR-1.json"
        revisions = []
        for data, files in (
            (before, ROWS_BASE),
            (after, {map_path: json.dumps({"schema": 2, "commit": "test: a change", "changed": [changed]}) + "\n"}),
        ):
            self.write(files)
            with open(os.path.join(self.repo, MOVED_FROM), "wb") as f:
                f.write(data)
            revisions.append(self.commit({}))
        return self.run_tool(map_path, *revisions)

    def test_a_file_that_is_not_utf_8_is_refused(self) -> None:
        """Two bytes that are not UTF-8 decode to one replacement character, so the unlisted test's edit is not seen."""
        got = self.judged(*(self.TEXT.format("latin-1", *values).encode("latin-1") for values in ((1, "é"), (2, "è"))))
        self.assertEqual(got.exit, 2, got.stdout + got.stderr)
        for side in ("before", "after"):
            self.assertIn(f"renamecheck: {side}: {MOVED_FROM} holds bytes that are not UTF-8\n", got.stdout)

    def assertNamesAnother(self, encoding: str, comment: str) -> None:
        one, two = (self.TEXT.format(encoding, value, "e") for value in (1, 2))
        got = self.judged(one.encode(), (two + comment).encode())
        self.assertEqual(got.exit, 2, got.stdout + got.stderr)
        self.assertIn(f"renamecheck: after: {MOVED_FROM} names an encoding that is not UTF-8\n", got.stdout)

    def test_a_file_that_names_another_encoding_is_refused(self) -> None:
        self.assertNamesAnother("latin-1", "")

    def test_a_comment_that_is_code_in_the_named_encoding_is_refused(self) -> None:
        """In UTF-7 the comment holds a line break and a statement; the proof reads a comment."""
        self.assertNamesAnother("utf-7", "# +AAo-del XTest.test_two")

    def test_a_utf_8_file_is_compared(self) -> None:
        got = self.judged(*(self.TEXT.format("utf-8", value, "é").encode() for value in (1, 2)))
        self.assertEqual((got.exit, got.stderr), (0, ""), got.stdout)


FLOOR_EDITS = [
    {"file": "gate/registry.json", "pointer": "/rows/0/min_wants", "from": 2, "to": 1},
    {"file": "gate/law.json", "pointer": "/instruments/0/min_wants", "from": 2, "to": 1},
    {"file": "gate/registry.json", "pointer": "/rows/1/min_wants", "from": 1, "to": 2},
    {"file": "gate/law.json", "pointer": "/instruments/1/min_wants", "from": 1, "to": 2},
]
BETWEEN_ROWS = "gate/tests/test_x.py"


class FloorEditCommandLineTest(RowsRepoCase):
    """A module moved between two pytests rows with the integer min_wants edits that move their floors, end to end."""

    def between_rows(self, edits: list[dict], runner: int, pytests: int) -> gorun.Result:
        rmap = {"schema": 2, "commit": "test: a move", "files": [{"from": MOVED_FROM, "to": BETWEEN_ROWS}]}
        if edits:
            rmap["edits"] = edits
        floors = {"gate/registry.json": _rows_registry(runner, pytests), "gate/law.json": _rows_law(runner, pytests)}
        if (runner, pytests) == (2, 1):
            floors = {}
        return self.move(BETWEEN_ROWS, rmap, "docs/sprints/s1-1c-13-renames/TR-1.json", floors)

    def test_a_module_moved_between_rows_with_its_floor_edits_is_equal(self) -> None:
        result = self.between_rows(FLOOR_EDITS, 1, 2)
        self.assertEqual(result.exit, 0, result.stdout + result.stderr)
        line = f"renamecheck: rows {MOVED_FROM} -> {BETWEEN_ROWS}: pytests: pytests-runner -> pytests\n"
        self.assertIn(line, result.stdout)

    def test_a_module_moved_between_rows_without_its_floor_edits_is_unequal(self) -> None:
        result = self.between_rows([], 2, 1)
        self.assertEqual(result.exit, 1, result.stdout + result.stderr)
        self.assertIn(
            "renamecheck: floors: pytests-runner: its scope lists 2 files before and 1 after, and no edit moves its "
            "min_wants\n",
            result.stdout,
        )

    def test_a_floor_edit_to_a_count_the_scope_does_not_list_is_unequal(self) -> None:
        edits = [*FLOOR_EDITS[:2], {**FLOOR_EDITS[2], "to": 3}, {**FLOOR_EDITS[3], "to": 3}]
        result = self.between_rows(edits, 1, 3)
        self.assertEqual(result.exit, 1, result.stdout + result.stderr)
        self.assertIn(
            "renamecheck: edits[2]: pytests min_wants 3, but its scope lists 2 tracked files after\n", result.stdout
        )

    def test_a_registry_floor_edit_without_its_law_edit_is_refused(self) -> None:
        rmap = {
            "schema": 2,
            "commit": "test: a move",
            "files": [{"from": MOVED_FROM, "to": BETWEEN_ROWS}],
            "edits": [FLOOR_EDITS[0], FLOOR_EDITS[2]],
        }
        floors = {"gate/registry.json": _rows_registry(1, 2)}
        result = self.move(BETWEEN_ROWS, rmap, "docs/sprints/s1-1c-13-renames/TR-1.json", floors)
        self.assertEqual(result.exit, 2, result.stdout + result.stderr)
        self.assertIn(
            "renamecheck: edits[0]: min_wants of row pytests-runner moves 2 → 1 in gate/registry.json and not in "
            "gate/law.json\n",
            result.stdout,
        )


REGISTRY = "gate/registry.json"
MISSING_TO = "gate/other/test_x.py"
MISSING_MAP_PATH = "docs/sprints/s1-1c-13-renames/TR-1.json"
MISSING_MAP = {"schema": 2, "commit": "test: a move", "files": [{"from": MOVED_FROM, "to": MISSING_TO}]}
UNPAIRED_REGISTRY = f"renamecheck: {REGISTRY} is added or deleted and no files or packages entry pairs it\n"


def _missing(side: str, rev: str) -> str:
    return f"{REGISTRY} is missing at {side} ({rev}); the rows are not judged"


class MissingRegistryCommandLineTest(RowsRepoCase):
    """A side without gate/registry.json: the rows that run a moved module and the floors cannot be read there, so the
    proof refuses (exit 2) rather than pass with them unjudged."""

    def sides(self, at_before: bool, at_after: bool) -> tuple[str, str]:
        """The two commits of a schema-2 move of test_x.py out of every pytests row, the registry present at the sides
        named."""
        before = self.commit({p: t for p, t in ROWS_BASE.items() if at_before or p != REGISTRY})
        self.git("rm", "-q", MOVED_FROM, *([REGISTRY] if at_before and not at_after else []))
        added = {REGISTRY: ROWS_BASE[REGISTRY]} if at_after and not at_before else {}
        after = self.commit({MISSING_TO: "X = 1\n", MISSING_MAP_PATH: json.dumps(MISSING_MAP) + "\n", **added})
        return before, after

    def moved(self, at_before: bool, at_after: bool) -> tuple[str, str, gorun.Result]:
        """The move's commits and the tool run on them."""
        before, after = self.sides(at_before, at_after)
        return before, after, self.run_tool(MISSING_MAP_PATH, before, after)

    def test_a_registry_the_commit_adds_is_refused_as_unpaired(self) -> None:
        _, _, result = self.moved(at_before=False, at_after=True)
        self.assertEqual(result.exit, 2, result.stdout + result.stderr)
        self.assertIn(UNPAIRED_REGISTRY, result.stdout)
        self.assertTrue(result.stdout.endswith("renamecheck: refused\n"), result.stdout)

    def test_a_registry_the_commit_deletes_is_refused_as_unpaired(self) -> None:
        _, _, result = self.moved(at_before=True, at_after=False)
        self.assertEqual(result.exit, 2, result.stdout + result.stderr)
        self.assertIn(UNPAIRED_REGISTRY, result.stdout)
        self.assertTrue(result.stdout.endswith("renamecheck: refused\n"), result.stdout)

    def test_a_registry_missing_at_both_sides_is_refused(self) -> None:
        before, after, result = self.moved(at_before=False, at_after=False)
        self.assertEqual((result.exit, result.stderr), (2, ""), result.stdout)
        expected = [_missing("before", before), _missing("after", after), "refused"]
        self.assertEqual(result.stdout, "".join(f"renamecheck: {line}\n" for line in expected))

    def test_a_registry_missing_at_both_sides_with_the_work_tree_after_is_refused(self) -> None:
        before = self.commit({p: t for p, t in ROWS_BASE.items() if p != REGISTRY})
        self.git("rm", "-q", MOVED_FROM)
        self.write({MISSING_TO: "X = 1\n", MISSING_MAP_PATH: json.dumps(MISSING_MAP) + "\n"})
        result = self.run_tool(MISSING_MAP_PATH, before)
        self.assertEqual((result.exit, result.stderr), (2, ""), result.stdout)
        expected = [_missing("before", before), _missing("after", "the work tree"), "refused"]
        self.assertEqual(result.stdout, "".join(f"renamecheck: {line}\n" for line in expected))

    def test_the_rows_check_refuses_a_side_without_the_registry_whatever_ran_before_it(self) -> None:
        """_with_rows itself fails closed: a verdict that passed every earlier check, with the registry at one side
        only, comes back refused for the other side, never returned as it was."""
        passed = renamecheck.Verdict((), (), (), (), 1, 0, 0)
        rmap = renamecheck.rename_map.load_map(MISSING_MAP_PATH, json.dumps(MISSING_MAP).encode("utf-8"))
        for at_before, side in ((False, "before"), (True, "after")):
            with self.subTest(missing_at=side):
                before, after = self.sides(at_before=at_before, at_after=not at_before)
                verdict = renamecheck._with_rows(self.repo, before, after, rmap, passed)
                self.assertEqual(verdict.refused, (_missing(side, before if side == "before" else after),))
