"""The Python rename proof's leftover strings of a moved module, through renamecheck.compare and the command line, on
module sets written by hand."""

import faulthandler
import json
import os
import sys
import tempfile
import unittest

from gate.bench import gorun, rename_map, renamecheck
from gate.bench.tests import test_renamecheck_cli as cli_harness

SORTER = "gate/canary/sorter.py"
TRIAGE = "gate/canary/triage.py"
USE = "gate/canary/use.py"
LONE = "gate/canary/lone.py"
ORDER = "def order(xs):\n    return sorted(xs)\n"
IMPORTER = (
    "from unittest import mock\n\nfrom gate.canary import {m}\n{left}\n\n\ndef run(xs):\n    return {m}.order(xs)\n"
)
MOVE_MAP = {"schema": 1, "commit": "refactor: names", "files": [{"from": SORTER, "to": TRIAGE}]}
CEILING_S = 60.0


def _compare(before: dict[str, str], after: dict[str, str], data: dict[str, object]) -> renamecheck.Verdict:
    changed = frozenset(p for p in before.keys() | after.keys() if before.get(p) != after.get(p))
    rmap = rename_map.load_map("test", json.dumps(data).encode())
    return renamecheck.compare(before, after, rmap, changed)


def _left_message(line: int, path: str = USE) -> str:
    return f'files[0]: {SORTER}: "sorter" is spelled in a string at {path}:{line}; list it in literals or kept'


class MovedModuleStringTest(unittest.TestCase):
    """A moved module's old path, dotted name and import source text left in any .py
    file's string is a hit, wherever the file is; a string holding the old name only inside a longer path or word is
    no hit."""

    LEFT = (
        ('X = mock.patch("gate.canary.sorter.order")', 4),
        ('SOURCE = "from gate.canary import sorter\\n"', 4),
        ('PATH = "gate/canary/sorter.py"', 4),
        ('DOTTED = "gate.canary.sorter"', 4),
        ('SOURCE = "import gate.canary.sorter\\n"', 4),
        ('LABEL = f"gate.canary.sorter{1}"', 4),
    )

    def moved(self, left: str) -> tuple[dict[str, str], dict[str, str]]:
        before = {SORTER: ORDER, USE: IMPORTER.format(m="sorter", left=left)}
        after = {TRIAGE: ORDER, USE: IMPORTER.format(m="triage", left=left)}
        return before, after

    def test_module_rename_with_one_unlisted_string_is_refused(self) -> None:
        for left, line in self.LEFT:
            with self.subTest(left=left):
                before, after = self.moved(left)
                verdict = _compare(before, after, MOVE_MAP)
                self.assertEqual((verdict.refused, verdict.differ), ((_left_message(line),), ()))

    def test_moved_module_dotted_string_in_a_module_importing_nothing_is_refused(self) -> None:
        before, after = self.moved("")
        before[LONE] = after[LONE] = 'NAME = "gate.canary.sorter"\n'
        verdict = _compare(before, after, MOVE_MAP)
        self.assertEqual((verdict.refused, verdict.differ), ((_left_message(1, LONE),), ()))

    def test_moved_module_string_listed_in_literals_is_equal(self) -> None:
        before, after = self.moved('PATH = "gate/canary/sorter.py"')
        after[USE] = after[USE].replace("gate/canary/sorter.py", "gate/canary/triage.py")
        literal = {"file": USE, "line": 4, "from": "gate/canary/sorter.py", "to": "gate/canary/triage.py"}
        verdict = _compare(before, after, dict(MOVE_MAP, literals=[literal]))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_moved_module_string_kept_is_equal(self) -> None:
        before, after = self.moved('DOTTED = "gate.canary.sorter"')
        kept = {"file": USE, "line": 4, "index": 0, "text": '"gate.canary.sorter"'}
        verdict = _compare(before, after, dict(MOVE_MAP, kept=[kept]))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_old_name_inside_a_longer_path_or_word_is_no_hit(self) -> None:
        # the positive witness: the same harness refuses the whole spelling (test_module_rename_with_one_unlisted…)
        # "tools/gate/canary/sorter.py" is no qualified hit, but it is one by the base-name rule (folders that end with
        # the old directory, whatever precedes them, as the Go proof's baseNameOccurrences): MovedFileBaseNameTest.HIT
        # holds it
        for left in (
            'PATH = "gate/canary/sorter.pyc"',
            'PATH = "gate/canary/sorter_old.py"',
            'DOTTED = "gate.canary.sorters"',
            'DOTTED = "xgate.canary.sorter"',
            'DOTTED = "old.gate.canary.sorter"',
            'SOURCE = "from gate.canary import sorters\\n"',
        ):
            with self.subTest(left=left):
                before, after = self.moved(left)
                verdict = _compare(before, after, MOVE_MAP)
                self.assertEqual((verdict.refused, verdict.differ), ((), ()))


class MovedFileBaseNameTest(unittest.TestCase):
    """A moved file's old base name with its extension, as a whole string token,
    after folders that end the old directory, or after a computed leading part, is a leftover in a .py string; after
    folders naming another directory, or inside a longer name, it is no hit."""

    HIT = (
        'PARTS = ("canary", "sorter.py")',
        'PATH = "canary/sorter.py"',
        'PATH = f"{mock}/sorter.py"',
        'PATH = "tools/gate/canary/sorter.py"',
        'PATH = "/repo/gate/canary/sorter.py"',
        'PATH = "./canary/sorter.py"',
        'PATH = f"{mock}/canary/sorter.py"',
    )
    NO_HIT = (
        'NAME = "mysorter.py"',
        'NAME = "sorter.pyc"',
        'PATH = "gate/runner/sorter.py"',
        'P = f"{mock}/x/sorter.py"',
    )

    def test_base_name_left_is_refused(self) -> None:
        for left in self.HIT:
            with self.subTest(left=left):
                verdict = _compare(*MovedModuleStringTest.moved(self, left), MOVE_MAP)
                self.assertEqual((verdict.refused, verdict.differ), ((_left_message(4),), ()))

    def test_base_name_inside_a_longer_name_or_another_directory_is_no_hit(self) -> None:
        for left in self.NO_HIT:
            with self.subTest(left=left):
                verdict = _compare(*MovedModuleStringTest.moved(self, left), MOVE_MAP)
                self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_base_name_listed_in_literals_is_equal(self) -> None:
        before = {SORTER: ORDER, USE: IMPORTER.format(m="sorter", left='PARTS = ("canary", "sorter.py")')}
        after = {TRIAGE: ORDER, USE: IMPORTER.format(m="triage", left='PARTS = ("canary", "triage.py")')}
        literal = {"file": USE, "line": 4, "from": '"sorter.py"', "to": '"triage.py"'}
        verdict = _compare(before, after, dict(MOVE_MAP, literals=[literal]))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_base_name_kept_is_equal(self) -> None:
        before, after = MovedModuleStringTest.moved(self, 'PARTS = ("canary", "sorter.py")')
        kept = {"file": USE, "line": 4, "index": 0, "text": '"sorter.py"'}
        verdict = _compare(before, after, dict(MOVE_MAP, kept=[kept]))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))


class MovedModuleCommandLineTest(unittest.TestCase):
    """Moved-module leftover strings through the command line, on a repo of two commits: each is refused (exit 2)."""

    def setUp(self) -> None:
        faulthandler.dump_traceback_later(CEILING_S, exit=True)
        self.addCleanup(faulthandler.cancel_dump_traceback_later)
        self.repo = ""

    def fresh_repo(self) -> None:
        tmp = tempfile.TemporaryDirectory(prefix="renamecheck-design-")
        self.addCleanup(tmp.cleanup)
        self.repo = tmp.name
        self.git("init", "-q", "-b", "main")

    def git(self, *args: str) -> str:
        result = gorun.run(
            ["git", *args], cwd=self.repo, env=cli_harness.RENAMECHECK_GIT_ENV, timeout_s=cli_harness.GIT_TIMEOUT_S
        )
        self.assertEqual((result.exit, result.timed_out), (0, False), result.stderr)
        return result.stdout

    def commit(self, files: dict[str, str], removed: tuple[str, ...] = ()) -> str:
        for path in removed:
            os.remove(os.path.join(self.repo, path))
        for path, text in files.items():
            os.makedirs(os.path.join(self.repo, os.path.dirname(path)), exist_ok=True)
            with open(os.path.join(self.repo, path), "w", encoding="utf-8") as f:
                f.write(text)
        self.git("add", "-A")
        self.git("commit", "-q", "--allow-empty", "-m", "change")
        return self.git("rev-parse", "HEAD").strip()

    def test_cli_moved_module_string_left_exit_2(self) -> None:
        for left in (*MovedModuleStringTest.LEFT[:3], (MovedFileBaseNameTest.HIT[0], 4)):
            with self.subTest(left=left[0]):
                self.fresh_repo()
                before = self.commit({SORTER: ORDER, USE: IMPORTER.format(m="sorter", left=left[0])})
                moved = {TRIAGE: ORDER, USE: IMPORTER.format(m="triage", left=left[0])}
                after = self.commit(moved | {cli_harness.RENAMECHECK_MAP_PATH: json.dumps(MOVE_MAP)}, removed=(SORTER,))
                result = gorun.run(
                    [
                        sys.executable,
                        "-I",
                        "-B",
                        cli_harness.RENAMECHECK_TOOL,
                        cli_harness.RENAMECHECK_MAP_PATH,
                        before,
                        after,
                    ],
                    cwd=self.repo,
                    env=cli_harness.RENAMECHECK_GIT_ENV,
                    timeout_s=cli_harness.RENAMECHECK_TIMEOUT_S,
                )
                self.assertEqual(
                    (result.exit, result.stdout),
                    (2, f"renamecheck: {_left_message(left[1])}\nrenamecheck: refused\n"),
                    result.stderr,
                )


WORK = "gate/canary/work.py"
CALLER = "gate/canary/caller.py"
OTHER = "gate/canary/other.py"
WORK_SOURCE = "def {f}():\n    return 1\n\n\nclass Job:\n    def {m}(self):\n        return 2\n"
CALLER_SOURCE = (
    "import gate.canary.work as wk\nfrom gate.canary import work\n\n\n"
    "def use():\n    return work.{f}() + wk.{f}() + work.Job().{m}()\n"
)
OBJECT_MAP = {
    "schema": 1,
    "commit": "refactor: names",
    "py": [
        {"module": "gate.canary.work", "object": "run_row", "to": "start_row"},
        {"module": "gate.canary.work", "object": "Job.zq_old", "to": "zq_new"},
    ],
}


class ObjectQualifiedStringTest(unittest.TestCase):
    """The qualified needles of a py object: <module>.<name> under every alias the module is imported as, the import
    source text, and <Class>.<member>, left in a string of a .py file that does not refer to the object."""

    def renamed(self, left: str) -> tuple[dict[str, str], dict[str, str]]:
        before = {
            WORK: WORK_SOURCE.format(f="run_row", m="zq_old"),
            CALLER: CALLER_SOURCE.format(f="run_row", m="zq_old"),
            OTHER: left + "\n",
        }
        after = {
            WORK: WORK_SOURCE.format(f="start_row", m="zq_new"),
            CALLER: CALLER_SOURCE.format(f="start_row", m="zq_new"),
            OTHER: left + "\n",
        }
        return before, after

    def test_object_qualified_spelling_left_in_an_unrelated_module_is_refused(self) -> None:
        run_row = 'py[0]: gate.canary.work:run_row: "run_row" is spelled in a string at gate/canary/other.py:1;'
        zq_old = 'py[1]: gate.canary.work:Job.zq_old: "zq_old" is spelled in a string at gate/canary/other.py:1;'
        for left, message in (
            ('NAME = "work.run_row"', run_row),
            ('NAME = "wk.run_row"', run_row),
            ('SOURCE = "from gate.canary.work import run_row\\n"', run_row),
            ('NAME = "Job.zq_old"', zq_old),
            ('NAME = "work.Job.zq_old"', zq_old),
        ):
            with self.subTest(left=left):
                before, after = self.renamed(left)
                verdict = _compare(before, after, OBJECT_MAP)
                self.assertEqual((verdict.refused, verdict.differ), ((message + " list it in literals or kept",), ()))

    def test_object_name_inside_a_longer_qualified_word_is_no_hit(self) -> None:
        # the positive witness: the same harness refuses "work.run_row" above
        for left in (
            'NAME = "network.run_row"',
            'NAME = "work.run_rows"',
            'NAME = "MyJob.zq_old"',
            'NAME = "Job.zq_older"',
            'SOURCE = "from gate.canary.workers import run_row\\n"',
        ):
            with self.subTest(left=left):
                before, after = self.renamed(left)
                verdict = _compare(before, after, OBJECT_MAP)
                self.assertEqual((verdict.refused, verdict.differ), ((), ()))


CLI = "gate/canary/cli.py"
CLI_SOURCE = (
    "import argparse\n\n\ndef {f}():\n    return 1\n\n\ndef parser():\n    p = argparse.ArgumentParser({prog})\n"
    "    p.add_argument({arguments})\n    return p\n"
)


class ArgparseLiteralTest(unittest.TestCase):
    """Argparse: a changed flag or dest string (and a choices string) is refused even if listed; a help or prog
    text listed stays a rename."""

    def judged(self, arguments: str, prog: str = "") -> renamecheck.Verdict:
        before = {CLI: CLI_SOURCE.format(f="dry", prog=prog, arguments=arguments)}
        after_arguments, after_prog = arguments.replace('"dry"', '"wet"'), prog.replace('"dry"', '"wet"')
        after_arguments = after_arguments.replace('"--dry"', '"--wet"')
        after = {CLI: CLI_SOURCE.format(f="wet", prog=after_prog, arguments=after_arguments)}
        line = 9 if prog else 10
        old = '"--dry"' if '"--dry"' in arguments else '"dry"'
        literal = {"file": CLI, "line": line, "from": old, "to": old.replace("dry", "wet")}
        data = {
            "schema": 1,
            "commit": "refactor: names",
            "py": [{"module": "gate.canary.cli", "object": "dry", "to": "wet"}],
            "literals": [literal],
        }
        return _compare(before, after, data)

    def test_changed_argparse_flag_dest_or_choice_listed_is_refused(self) -> None:
        for arguments, old in (
            ('"--dry"', '"--dry"'),
            ('"--x", dest="dry"', '"dry"'),
            ('"--mode", choices=("dry", "other")', '"dry"'),
        ):
            with self.subTest(arguments=arguments):
                verdict = self.judged(arguments)
                message = (
                    f'literals[0]: "{old}" at gate/canary/cli.py:10 is an argparse flag, dest or choice;'
                    " a CLI change is not a rename"
                )
                self.assertEqual(verdict.refused, (message,))

    def test_argparse_help_or_prog_listed_is_equal(self) -> None:
        for arguments, prog in (('"--x", help="dry"', ""), ('"--x"', 'prog="dry"')):
            with self.subTest(arguments=arguments, prog=prog):
                verdict = self.judged(arguments, prog)
                self.assertEqual((verdict.refused, verdict.differ), ((), ()))


ZZ_WORK = "gate/zz/work.py"
ZZ_TEST = "gate/zz/t.py"
RUN_ROW_MAP = {
    "schema": 1,
    "commit": "refactor: names",
    "py": [{"module": "gate.zz.work", "object": "run_row", "to": "start_row"}],
}


class UntestedNamesTest(unittest.TestCase):
    """Further rules of the proof, each through renamecheck.compare: a vars/args key compared in a test, a checked
    document, a listed patch object and a kept stutter module name."""

    def test_vars_args_key_compared_in_test_is_refused(self) -> None:
        cli = (
            "import argparse\n\n\ndef parse():\n    p = argparse.ArgumentParser()\n"
            '    p.add_argument("--dry")\n    return p.parse_args([])\n'
        )
        test = 'from gate.zz import cli, m\n\n\ndef test():\n    return vars(cli.parse())["dry"] == m.{f}()\n'
        before = {"gate/zz/cli.py": cli, "gate/zz/m.py": "def dry():\n    return 1\n", ZZ_TEST: test.format(f="dry")}
        after = {"gate/zz/cli.py": cli, "gate/zz/m.py": "def wet():\n    return 1\n", ZZ_TEST: test.format(f="wet")}
        data = {"schema": 1, "commit": "refactor: names", "py": [{"module": "gate.zz.m", "object": "dry", "to": "wet"}]}
        verdict = _compare(before, after, data)
        message = 'py[0]: gate.zz.m:dry: "dry" is spelled in a string at gate/zz/t.py:5; list it in literals or kept'
        self.assertEqual((verdict.refused, verdict.differ), ((message,), ()))

    def test_checked_document_is_equal(self) -> None:
        work = "def {f}():\n    return 1\n"
        before = {ZZ_WORK: work.format(f="run_row"), "docs/zz/rec.md": "gate.zz.work.run_row\n"}
        after = {ZZ_WORK: work.format(f="start_row"), "docs/zz/rec.md": "gate.zz.work.run_row\n"}
        verdict = _compare(before, after, dict(RUN_ROW_MAP, checked=["docs/zz/rec.md"]))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))
        # the positive witness: the unlisted twin is refused
        unlisted = _compare(before, after, RUN_ROW_MAP)
        self.assertEqual(unlisted.refused, ('leftover docs/zz/rec.md:1: "gate.zz.work.run_row" (qualified)',))

    def test_module_level_rename_reached_through_imports_with_listed_patch_object_is_equal(self) -> None:
        work = "def {f}():\n    return 1\n"
        use = "from gate.zz import work\nfrom gate.zz.work import {f}\n\n\ndef use():\n    return work.{f}() + {f}()\n"
        test = (
            "from unittest import mock\n\nfrom gate.zz import work\n\n\ndef test():\n"
            '    with mock.patch.object(work, "{f}"):\n        return work.{f}()\n'
        )
        sides = [
            {ZZ_WORK: work.format(f=f), "gate/zz/use.py": use.format(f=f), ZZ_TEST: test.format(f=f)}
            for f in ("run_row", "start_row")
        ]
        literal = {"file": ZZ_TEST, "line": 7, "from": '"run_row"', "to": '"start_row"'}
        verdict = _compare(sides[0], sides[1], dict(RUN_ROW_MAP, literals=[literal]))
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_stutter_module_name_kept_is_equal(self) -> None:
        anchors = "def {f}():\n    return 1\n"
        use = (
            "import gate.zz.anchors\nfrom gate.zz import anchors\n\n\n"
            "def use():\n    return anchors.{f}() + gate.zz.anchors.{f}()\n"
        )
        sides = [
            {"gate/zz/anchors.py": anchors.format(f=f), "gate/zz/use.py": use.format(f=f)} for f in ("anchors", "check")
        ]
        data = {
            "schema": 1,
            "commit": "refactor: names",
            "py": [{"module": "gate.zz.anchors", "object": "anchors", "to": "check"}],
        }
        verdict = _compare(sides[0], sides[1], data)
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))

    def test_module_rename_with_importers_and_law_lists_is_equal(self) -> None:
        """A .py module moved, its importers moved, and its repo-relative path in gate/law.json's `code` list and
        in gate/registry.json's scope, and its dotted name there, changed by the path forms: equal."""
        sort = "def order(xs):\n    return sorted(xs)\n"
        use = (
            "from gate.zz import {m}\nimport gate.zz.{m}\n\n\n"
            "def run(xs):\n    return {m}.order(xs) + gate.zz.{m}.order(xs)\n"
        )
        law = '{{"paths": [{{"path": "gate/zz/{m}.py", "kind": "code"}}, {{"path": "gate/run.py", "kind": "code"}}]}}\n'
        registry = (
            '{{"schema": 1, "rows": [{{"id": "zz", "timeout_s": 60, "blocking": true, "needs": null,'
            ' "scope": ["gate/zz/{m}.py", "gate/zz/use.py"], "entry": "gate.zz.{m}"}}]}}\n'
        )
        sides = [
            {
                f"gate/zz/{m}.py": sort,
                "gate/zz/use.py": use.format(m=m),
                "gate/law.json": law.format(m=m),
                "gate/registry.json": registry.format(m=m),
            }
            for m in ("sort", "triage")
        ]
        data = {
            "schema": 1,
            "commit": "refactor: names",
            "files": [{"from": "gate/zz/sort.py", "to": "gate/zz/triage.py"}],
        }
        verdict = _compare(sides[0], sides[1], data)
        self.assertEqual((verdict.refused, verdict.differ), ((), ()))
        self.assertEqual(verdict.modules, 2)
