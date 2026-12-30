"""The runner's three canary commands: thin calls into gate/canary, each CanaryError written to <dir>/error.txt with
exit 2. Never the network: the feeds are the recorded ones, the archives the fake seam in support."""

import contextlib
import email.message
import io
import json
import os
import tempfile
import unittest

from gate.canary.candidate import CanaryError
from gate.canary.tests import support as canary_support
from gate.canary.tests.support import REPO
from gate.runner import main
from gate.toolchain import manifest
from gate.toolchain.tests import support

MANIFEST_ID = (
    "gate.toolchain.tests.test_manifest.Load.test_the_committed_tools_json_loads_in_file_order_for_both_platforms"
)
FAIL_BLOCK = """\
======================================================================
FAIL: test_the_committed_tools_json_loads_in_file_order_for_both_platforms ({id}) (platform='{platform}')
----------------------------------------------------------------------
Traceback (most recent call last):
  File "/x/gate/toolchain/tests/test_manifest.py", line 152, in test_the_committed_tools_json_loads_in_file_order
    self.assertEqual(
AssertionError: Lists differ: ['/c/python-3.15.2-6767ca67fdcf', '/c/python-floor'] != ['/c/python-3.15.2-285a6b924713']

First differing element 0:
'/c/python-3.15.2-6767ca67fdcf'
"""
EXCEPTION_LINE = (
    "AssertionError: Lists differ: ['/c/python-3.15.2-6767ca67fdcf', '/c/python-floor'] != "
    "['/c/python-3.15.2-285a6b924713']"
)
# One pin test, with the pattern gate/canary/pin_tests.json holds for it.
PIN_TESTS = {
    "schema": 1,
    "note": "the summary tests' own",
    "entries": [
        {
            "id": MANIFEST_ID,
            "row": "pyfloor",
            "pattern": "AssertionError: Lists differ: \\[(?:\\('py|'/c/py)",
            "measured": "2026-11-13",
        },
    ],
}
TAIL = """\
----------------------------------------------------------------------
Ran 45 tests in 2.305s

FAILED (failures=2)
"""


def write(path: str, text: str) -> str:
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8") as f:
        f.write(text)
    return path


def read(path: str) -> str:
    with open(path, encoding="utf-8") as f:
        return f.read()


def run(command, *args, **kwargs) -> tuple[int, str]:
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        code = command(*args, **kwargs)
    return code, out.getvalue()


def recorded_get(url: str, headers) -> tuple[int, email.message.Message, bytes]:
    feeds = (("go.dev", "go"), ("golangci", "golangci-lint"), ("ruff", "ruff"), ("pypi", "lark"))
    name = next((tool for needle, tool in feeds if needle in url), "python")
    with open(os.path.join(canary_support.FEEDS, canary_support.FEED_FILE[name]), "rb") as f:
        return 200, email.message.Message(), f.read()


class Feeds(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo, self.out = tmp.name, os.path.join(tmp.name, "candidate")
        write(os.path.join(self.repo, "tools.json"), json.dumps(canary_support.pinned()))

    def test_every_tools_feed_is_written(self):
        code, said = run(
            main.canary_feeds,
            ["--out", os.path.join(self.out, "feeds.json")],
            repo=self.repo,
            environ={"GITHUB_TOKEN": "t"},
            get=recorded_get,
        )
        self.assertEqual(code, 0, said)
        self.assertTrue(said.endswith("GATE PASSED\nexit: 0\n"), said)
        self.assertEqual(json.loads(read(os.path.join(self.out, "feeds.json"))), canary_support.feeds())
        self.assertFalse(os.path.exists(os.path.join(self.out, "error.txt")))

    def test_a_spent_rate_limit_is_written_to_error_txt_and_exits_2(self):
        def spent(url, headers):
            if "github" not in url:
                return recorded_get(url, headers)
            answer = email.message.Message()
            answer["x-ratelimit-remaining"], answer["x-ratelimit-limit"], answer["x-ratelimit-reset"] = "0", "1000", "0"
            return 403, answer, b"{}"

        code, said = run(
            main.canary_feeds,
            ["--out", os.path.join(self.out, "feeds.json")],
            repo=self.repo,
            environ={"GITHUB_TOKEN": "t"},
            get=spent,
        )
        self.assertEqual(code, 2, said)
        self.assertTrue(said.endswith("GATE FAILED\nexit: 2\n"), said)
        want = "python: GitHub's rate limit (1000/h) is spent until 1970-01-01T00:00:00Z\n"
        self.assertEqual(read(os.path.join(self.out, "error.txt")), want)
        self.assertFalse(os.path.exists(os.path.join(self.out, "feeds.json")))

    def test_no_token_is_an_error_txt(self):
        code, _ = run(
            main.canary_feeds,
            ["--out", os.path.join(self.out, "feeds.json")],
            repo=self.repo,
            environ={},
            get=recorded_get,
        )
        self.assertEqual(code, 2)
        self.assertIn("GITHUB_TOKEN", read(os.path.join(self.out, "error.txt")))


class Candidate(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = tmp.name
        self.pins = canary_support.pinned()
        write(os.path.join(self.tmp, "tools.json"), json.dumps(self.pins))
        self.feeds = write(os.path.join(self.tmp, "candidate", "feeds.json"), json.dumps(canary_support.feeds()))
        self.out = os.path.join(self.tmp, "candidate")

    def test_the_candidate_and_its_upgrades_are_written_with_run_version_lines(self):
        ran = []

        def version_line(tool, archive, strip, platform, scratch):
            self.assertTrue(os.path.isfile(archive))
            ran.append((tool["name"], strip, platform))
            return f"{tool['name']} as run"

        code, said = run(
            main.canary_candidate,
            ["--feeds", self.feeds, "--out", self.out + "/"],
            repo=self.tmp,
            archive=canary_support.FakeArchive(self, self.pins),
            version_line=version_line,
        )
        self.assertEqual(code, 0, said)
        platform = manifest.platform_key()
        # The recorded feeds' upgrades: both pythons' build tag, ruff's patch.
        self.assertEqual([name for name, _, _ in ran], ["python", "python-floor", "ruff"])
        self.assertEqual({p for _, _, p in ran}, {platform})
        upgrades = json.loads(read(os.path.join(self.out, "upgrades.json")))
        self.assertEqual(
            upgrades["upgrades"],
            [
                {"latest": "3.15.2", "name": "python", "note": "build 20261026 → 20261110", "pinned": "3.15.2"},
                {"latest": "3.12.16", "name": "python-floor", "note": "build 20261026 → 20261110", "pinned": "3.12.16"},
                {"latest": "0.17.5", "name": "ruff", "note": "", "pinned": "0.17.3"},
            ],
        )
        self.assertIsInstance(upgrades["newer_lines"], list)
        path = os.path.join(self.out, "tools.json")
        tools = {t["name"]: t for t in json.loads(read(path))["tools"]}
        self.assertEqual(tools["ruff"]["version_line"], "ruff as run")
        self.assertEqual(tools["go"]["version_line"], canary_support.tool(self.pins, "go")["version_line"])
        for p in canary_support.PLATFORMS:
            self.assertEqual(len(manifest.load(path, p)), len(self.pins["tools"]))
        self.assertFalse(os.path.exists(os.path.join(self.out, "error.txt")))

    def test_a_canary_error_through_main_is_error_txt_and_exit_2(self):
        empty = write(os.path.join(self.tmp, "empty.json"), "{}")
        code, said = run(main.main, ["canary-candidate", "--feeds", empty, "--out", self.out + "/"])
        self.assertEqual(code, 2, said)
        self.assertTrue(said.endswith("GATE FAILED\nexit: 2\n"), said)
        self.assertEqual(read(os.path.join(self.out, "error.txt")), "python: no feed was fetched\n")
        self.assertFalse(os.path.exists(os.path.join(self.out, "tools.json")))

    def test_the_version_line_is_the_archives_answer_with_gos_template_kept(self):
        for name, argv, pinned, answer, want in (
            (
                "go",
                ["bin/go", "version"],
                "go version go1.27.5 {goos}/{goarch}",
                "go version go1.27.5 linux/amd64",
                "go version go1.27.5 {goos}/{goarch}",
            ),
            ("ruff", ["ruff", "--version"], "ruff 0.17.5", "ruff 0.17.5", "ruff 0.17.5"),
        ):
            with self.subTest(name):
                script = f"#!/bin/sh\necho '{answer}'\n".encode()
                archive = support.write_archive(
                    os.path.join(self.tmp, f"{name}.tar.gz"),
                    [
                        support.Member(f"{name}/", "d", mode=0o755),
                        support.Member(f"{name}/{argv[0]}", data=script, mode=0o755),
                    ],
                )
                tool = {"name": name, "version_argv": argv, "version_line": pinned}
                self.assertEqual(main._version_line(tool, archive, f"{name}/", "linux-amd64", self.tmp), want)

    def test_a_version_argv_that_fails_is_a_canary_error(self):
        archive = support.write_archive(
            os.path.join(self.tmp, "bad.tar.gz"),
            [support.Member("bad/", "d", mode=0o755), support.Member("bad/x", data=b"#!/bin/sh\nexit 3\n", mode=0o755)],
        )
        with self.assertRaisesRegex(CanaryError, r"^bad linux-amd64: x --version exit 3"):
            main._version_line(
                {"name": "bad", "version_argv": ["x", "--version"], "version_line": "x"},
                archive,
                "bad/",
                "linux-amd64",
                self.tmp,
            )


class Summary(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = tmp.name
        self.repo = os.path.join(self.tmp, "repo")  # the summary's own world: tools.json and pin_tests.json
        with open(os.path.join(REPO, "tools.json"), encoding="utf-8") as f:
            self.tools = write(os.path.join(self.repo, "tools.json"), f.read())
        write(os.path.join(self.repo, "gate", "canary", "pin_tests.json"), json.dumps(PIN_TESTS))
        # The registry the summary holds each job's records to: the real pyfloor row alone, so
        # a lint job that records its parity and pyfloor rows recorded every row.
        with open(os.path.join(REPO, "gate", "registry.json"), encoding="utf-8") as f:
            registry = json.load(f)
        registry["rows"] = [row for row in registry["rows"] if row["id"] == "pyfloor"]
        write(os.path.join(self.repo, "gate", "registry.json"), json.dumps(registry))
        self.artifacts = os.path.join(self.tmp, "artifacts")
        self.candidate = os.path.join(self.tmp, "candidate")
        self.summary = write(os.path.join(self.tmp, "step-summary.md"), "# before\n")
        os.makedirs(self.artifacts)

    def summarize(self, needs: dict) -> tuple[int, str]:
        argv = [
            "--artifacts",
            self.artifacts,
            "--candidate",
            self.candidate,
            "--attempt",
            "1",
            "--summary",
            self.summary,
        ]
        return run(main.canary_summary, argv, repo=self.repo, environ={"NEEDS": json.dumps(needs)})

    def record(self, job: str, row: str, verdict: str, stdout: str, stderr: dict[str, str]) -> None:
        """`row`'s record and output in `job`'s artifact, and the job's parity record (passed) when it has none yet:
        every job's runner records parity first."""
        base = os.path.join(self.artifacts, f"records-{job}-1")
        parity = os.path.join(base, "records", job, "parity.json")
        if row != "parity" and not os.path.exists(parity):
            write(parity, json.dumps({"id": "parity", "job": job, "verdict": "pass", "reason": "covered 6"}))
        record = {"id": row, "job": job, "verdict": verdict, "reason": f"exit 1: {row} failed", "blocking": True}
        write(os.path.join(base, "records", job, f"{row}.json"), json.dumps(record))
        write(os.path.join(base, "rows", job, row, "stdout"), stdout)
        for module, text in stderr.items():
            write(os.path.join(base, "rows", job, row, "py", f"{module}.stderr"), text)

    def test_a_failed_candidate_job_names_its_error_txt_first(self):
        # The rate limit named on the summary's first line, and the canary red.
        write(os.path.join(self.candidate, "error.txt"), "python: GitHub's rate limit (1000/h) is spent until X\n")
        code, said = self.summarize({"candidate": {"result": "failure"}, "lint": {"result": "skipped"}})
        self.assertEqual(code, 1, said)
        first = "Upgrades: unknown — the candidate job failure: python: GitHub's rate limit (1000/h) is spent until X"
        self.assertTrue(said.startswith(first + "\n"), said)
        self.assertIn("canary: the candidate job ended failure", said)
        self.assertIn("canary: no records from job lint", said)
        self.assertTrue(said.endswith("GATE FAILED\nexit: 1\n"), said)
        self.assertEqual(read(self.summary), "# before\n" + said.removesuffix("GATE FAILED\nexit: 1\n"))

    def test_a_pin_red_read_from_the_rows_stderr_is_a_pin_to_update(self):
        os.makedirs(self.candidate)
        write(os.path.join(self.candidate, "tools.json"), read(self.tools))
        write(os.path.join(self.candidate, "upgrades.json"), '{"newer_lines":[],"upgrades":[]}\n')
        blocks = "".join(FAIL_BLOCK.format(id=MANIFEST_ID, platform=p) for p in canary_support.PLATFORMS) + TAIL
        self.record(
            "lint",
            "pyfloor",
            "fail",
            "failed: gate/toolchain/tests/test_manifest.py: pyshim: gate.toolchain.tests.test_manifest: failed 1\n",
            {"gate.toolchain.tests.test_manifest": blocks},
        )
        code, said = self.summarize({"candidate": {"result": "success"}, "lint": {"result": "failure"}})
        self.assertEqual(code, 0, said)
        self.assertIn(f"Pins to update: {MANIFEST_ID} (gate/toolchain/tests/test_manifest.py)\n", said)
        self.assertIn("Breaks: none\n", said)

    def test_a_failed_module_without_a_failure_block_is_a_break(self):
        row = os.path.join(self.tmp, "row")
        write(
            os.path.join(row, "stdout"),
            "failed: gate/a/tests/test_b.py: exit 1, and the shim made no report\n"
            "failed: gate/toolchain/tests/test_manifest.py: pyshim: gate.toolchain.tests.test_manifest: failed 2\n",
        )
        blocks = "".join(FAIL_BLOCK.format(id=MANIFEST_ID, platform=p) for p in canary_support.PLATFORMS) + TAIL
        write(os.path.join(row, "py", "gate.toolchain.tests.test_manifest.stderr"), blocks)
        text = EXCEPTION_LINE
        self.assertEqual(
            main._failures(row, "pytests"),
            [
                ["pytests", "gate/a/tests/test_b.py: exit 1, and the shim made no report"],
                [MANIFEST_ID, text],
                [MANIFEST_ID, text],
            ],
        )


# A real subtest in the pin test's own module: test_manifest.py's `with self.subTest(name):` (a positional msg).
SUBTEST_ID = "gate.toolchain.tests.test_manifest.Load.test_the_top_level_shape_is_checked"
SUBTEST_BLOCK = """\
======================================================================
FAIL: test_the_top_level_shape_is_checked ({id}) [tools empty]
----------------------------------------------------------------------
Traceback (most recent call last):
  File "/x/gate/toolchain/tests/test_manifest.py", line 224, in test_the_top_level_shape_is_checked
    self.assert_refused(doc)
AssertionError: ManifestError not raised
"""


class SummaryBreaks(unittest.TestCase):
    # Summary's world (a repo with tools.json and pin_tests.json, the artifacts, the candidate), without
    # running its own tests a second time.
    setUp = Summary.setUp
    summarize = Summary.summarize
    record = Summary.record

    def test_a_subtest_failure_with_a_message_beside_a_pin_red_is_still_a_break(self):
        # unittest prints a subtest with a message as `FAIL: <name> (<id>) [<msg>]` (and `[<msg>] (<params>)`).
        # main._FAILURE reads the id whatever follows it, so this block is read beside the pin's: a block left unread
        # would leave the record holding pin failures only, and the sort would file a real failure under "Pins to
        # update" with "Breaks: none" and exit 0.
        os.makedirs(self.candidate)
        write(os.path.join(self.candidate, "tools.json"), read(self.tools))
        write(os.path.join(self.candidate, "upgrades.json"), '{"newer_lines":[],"upgrades":[]}\n')
        blocks = "".join(FAIL_BLOCK.format(id=MANIFEST_ID, platform=p) for p in canary_support.PLATFORMS)
        blocks += SUBTEST_BLOCK.format(id=SUBTEST_ID) + TAIL.replace("failures=2", "failures=3")
        self.record(
            "lint",
            "pyfloor",
            "fail",
            "failed: gate/toolchain/tests/test_manifest.py: pyshim: gate.toolchain.tests.test_manifest: failed 3\n",
            {"gate.toolchain.tests.test_manifest": blocks},
        )
        code, said = self.summarize({"candidate": {"result": "success"}, "lint": {"result": "failure"}})
        self.assertIn(SUBTEST_ID, said, "the subtest's failure is named nowhere")
        self.assertNotIn("Breaks: none\n", said)
        self.assertEqual(code, 1, said)

    def test_a_job_whose_artifact_lacks_most_of_its_rows_is_not_pins_only(self):
        # canary_summary holds a job's records to the registry's T4 rows for that job, as the gate's own summarize
        # marks each absent row "missing: no job recorded it". The runner writes a record as each step ends
        # (scheduler.py), so a lint job whose runner died after its pyfloor step (the candidate's own CPython is the
        # runner's interpreter) uploads one pin-red record and ends failure; read alone, it would give "Breaks:
        # none", exit 0, for the rows that never ran.
        with open(os.path.join(REPO, "gate", "registry.json"), encoding="utf-8") as f:
            write(os.path.join(self.repo, "gate", "registry.json"), f.read())
        os.makedirs(self.candidate)
        write(os.path.join(self.candidate, "tools.json"), read(self.tools))
        write(os.path.join(self.candidate, "upgrades.json"), '{"newer_lines":[],"upgrades":[]}\n')
        blocks = "".join(FAIL_BLOCK.format(id=MANIFEST_ID, platform=p) for p in canary_support.PLATFORMS)
        self.record(
            "lint",
            "pyfloor",
            "fail",
            "failed: gate/toolchain/tests/test_manifest.py: pyshim: gate.toolchain.tests.test_manifest: failed 2\n",
            {"gate.toolchain.tests.test_manifest": blocks + TAIL},
        )
        code, said = self.summarize({"candidate": {"result": "success"}, "lint": {"result": "failure"}})
        self.assertNotIn("Breaks: none\n", said)
        self.assertIn("ruff", said.split("Breaks:", 1)[-1], "the lint job's unrecorded rows are named nowhere")
        self.assertEqual(code, 1, said)


# unittest's header for a subtest given a message, alone and with parameters, written by hand.
MSG_BLOCK = """\
======================================================================
FAIL: test_shape ({id}) [tools empty]
----------------------------------------------------------------------
Traceback (most recent call last):
  File "/x/gate/a/tests/test_b.py", line 9, in test_shape
    self.fail("x")
AssertionError: ManifestError not raised
"""
MSG_PARAMS_BLOCK = """\
======================================================================
ERROR: test_shape ({id}) [tools empty] (platform='linux-amd64')
----------------------------------------------------------------------
Traceback (most recent call last):
  File "/x/gate/a/tests/test_b.py", line 9, in test_shape
    raise KeyError("go")
KeyError: 'go'
"""
SHAPE_ID = "gate.a.tests.test_b.Shape.test_shape"


def counted(failures: int, errors: int = 0) -> str:
    """unittest's closing lines for a failed module (TextTestRunner, as pyshim runs it)."""
    said = ", ".join(f"{k}={n}" for k, n in (("failures", failures), ("errors", errors)) if n)
    return f"{'-' * 70}\nRan 9 tests in 0.1s\n\nFAILED ({said})\n"


class FailureBlocks(unittest.TestCase):
    """Every failure block unittest prints is read, whatever follows its id; a module whose reported count is not the
    blocks read is a break naming both, so an unread block can never hide behind a pin."""

    def row(self, stderr: str) -> str:
        tmp = tempfile.TemporaryDirectory(prefix="canary-")
        self.addCleanup(tmp.cleanup)
        write(os.path.join(tmp.name, "stdout"), "failed: gate/a/tests/test_b.py: pyshim: gate.a.tests.test_b: failed\n")
        write(os.path.join(tmp.name, "py", "gate.a.tests.test_b.stderr"), stderr)
        return tmp.name

    def test_a_subtest_header_with_a_message_is_read(self):
        # _FAILURE reads both headers, so both blocks are read.
        stderr = MSG_BLOCK.format(id=SHAPE_ID) + MSG_PARAMS_BLOCK.format(id=SHAPE_ID) + counted(1, 1)
        self.assertEqual(
            main._failures(self.row(stderr), "pytests"),
            [[SHAPE_ID, "AssertionError: ManifestError not raised"], [SHAPE_ID, "KeyError: 'go'"]],
        )

    def test_fewer_blocks_read_than_reported_is_a_break_naming_both(self):
        # An unreadable header (here one with no id) leaves fewer blocks read than the module's count reports.
        unreadable = MSG_BLOCK.format(id=SHAPE_ID).replace(f"test_shape ({SHAPE_ID}) [tools empty]", "test_shape")
        stderr = MSG_BLOCK.format(id=SHAPE_ID) + unreadable + counted(2)
        self.assertEqual(
            main._failures(self.row(stderr), "pytests"),
            [
                ["pytests", "gate.a.tests.test_b: 2 failures reported, 1 read"],
                [SHAPE_ID, "AssertionError: ManifestError not raised"],
            ],
        )

    def test_blocks_with_no_failed_count_are_a_break(self):
        # Blocks with no count to hold them to are never taken as the module's whole story.
        stderr = MSG_BLOCK.format(id=SHAPE_ID)
        self.assertEqual(
            main._failures(self.row(stderr), "pytests"),
            [
                ["pytests", "gate.a.tests.test_b: no FAILED count reported, 1 read"],
                [SHAPE_ID, "AssertionError: ManifestError not raised"],
            ],
        )


class JobRows(unittest.TestCase):
    """Each job's records are held to the registry's T4 rows for that job plus its parity row, as
    gate/runner/summarize.py holds CI's (an absent row is never a pass)."""

    setUp = Summary.setUp
    summarize = Summary.summarize
    record = Summary.record

    def candidate_written(self) -> None:
        os.makedirs(self.candidate)
        write(os.path.join(self.candidate, "tools.json"), read(self.tools))
        write(os.path.join(self.candidate, "upgrades.json"), '{"newer_lines":[],"upgrades":[]}\n')

    def registry_of(self, *ids: str) -> None:
        with open(os.path.join(REPO, "gate", "registry.json"), encoding="utf-8") as f:
            doc = json.load(f)
        doc["rows"] = [row for row in doc["rows"] if row["id"] in ids]
        self.assertEqual(sorted(row["id"] for row in doc["rows"]), sorted(ids))
        write(os.path.join(self.repo, "gate", "registry.json"), json.dumps(doc))

    def test_a_row_missing_and_a_row_unknown_are_breaks(self):
        # canary_summary reads the registry, so the job's missing ruff row and its unknown ghost row are named,
        # never "Breaks: none", exit 0.
        self.registry_of("pyfloor", "ruff")
        self.candidate_written()
        self.record("lint", "parity", "pass", "", {})
        self.record("lint", "pyfloor", "pass", "", {})
        self.record("lint", "ghost", "pass", "", {})
        code, said = self.summarize({"candidate": {"result": "success"}, "lint": {"result": "success"}})
        self.assertIn(
            "Breaks: canary: job lint recorded ghost, not in the registry, canary: job lint recorded no ruff\n", said
        )
        self.assertEqual(code, 1, said)

    def test_every_row_recorded_is_no_break(self):
        # The positive witness for the test above: the same world with every row recorded and none unknown.
        self.registry_of("pyfloor", "ruff")
        self.candidate_written()
        for row in ("parity", "pyfloor", "ruff"):
            self.record("lint", row, "pass", "", {})
        code, said = self.summarize({"candidate": {"result": "success"}, "lint": {"result": "success"}})
        self.assertIn("Breaks: none\n", said)
        self.assertEqual(code, 0, said)

    def test_no_registry_is_the_commands_error(self):
        # The summary never runs without the registry it holds the jobs to.
        path = os.path.join(self.repo, "gate", "registry.json")
        if os.path.exists(path):  # the world's own registry, if its setUp wrote one
            os.remove(path)
        self.candidate_written()
        self.record("lint", "parity", "pass", "", {})
        code, said = self.summarize({"candidate": {"result": "success"}, "lint": {"result": "success"}})
        self.assertEqual(code, 2, said)
        self.assertIn("registry.json", said)


if __name__ == "__main__":
    unittest.main()
