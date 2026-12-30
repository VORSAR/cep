"""Both go.mod toolchain lines name tools.json's Go.

No other check compares them, so a Go bump in tools.json could leave either line stale with nothing red. The pin is
read with the manifest's own loader; the failure names the file and both versions. A scratch copy whose go.mod says
another toolchain is the witness that the check reads the line it names.

No ToolchainLines test names a Go version: each reads the pin from SOURCE's tools.json, so a Go bump edits tools.json
and the two go.mod lines only, and under the weekly canary's candidate (tools.json's go moved, the go.mod lines not)
every one of them fails only by the stale-line rule, its exception line naming each stale line in full ("tools.json
pins go…"), the text the canary's pin pattern for these tests finds (gate/canary/pin_tests.json).
"""

import json
import os
import shutil
import tempfile
import unittest

from gate.canary import sort
from gate.canary.tests.support import LINE_NAMES, LINES, pin_tests_text
from gate.toolchain import manifest
from gate.toolchain.tests import support

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
GOMODS = ("go.mod", "gate/proofs/go.mod")


def go_pin(repo: str) -> str:
    """The go version tools.json pins in `repo`, read with the manifest's own loader."""
    tools = manifest.load(os.path.join(repo, "tools.json"), manifest.platform_key())
    return next(tool.version for tool in tools if tool.name == "go")


def stale_lines(repo: str) -> list[str]:
    """One text per go.mod whose `toolchain` line is not tools.json's go version (a missing line is one too)."""
    pinned = go_pin(repo)
    found = []
    for rel in GOMODS:
        with open(os.path.join(repo, rel), encoding="utf-8") as f:
            lines = [line.split() for line in f.read().splitlines()]
        named = [words[1] for words in lines if len(words) == 2 and words[0] == "toolchain"]
        said = f"says toolchain {named[0]}" if len(named) == 1 else f"has {len(named)} toolchain lines"
        if named != [pinned]:
            found.append(f"{rel} {said}, tools.json pins {pinned}: update the toolchain line with the bump")
    return found


class ToolchainLines(support.ToolchainTest):
    SOURCE = REPO  # the tree whose tools.json and go.mod files the tests read; a subclass points it at a candidate's
    STALE = "go1.0.0"  # a toolchain no pin can be: Go 1.0 predates go.mod

    def copy_repo(self) -> str:
        for rel in ("tools.json", *GOMODS):
            dest = os.path.join(self.repo, rel)
            os.makedirs(os.path.dirname(dest), exist_ok=True)
            shutil.copyfile(os.path.join(self.SOURCE, rel), dest)
        return self.repo

    def assert_agrees(self, repo: str, what: str) -> None:
        """Every toolchain line in `repo` names its tools.json's go; a failure's first line names each stale line."""
        if stale := stale_lines(repo):
            self.fail(f"{what}: {'; '.join(stale)}")

    def edit(self, repo: str, rel: str, old: str, new: str) -> None:
        path = os.path.join(repo, rel)
        with open(path, encoding="utf-8") as f:
            text = f.read()
        self.assertEqual(text.count(old), 1, f"{rel} holds {old!r} once")
        with open(path, "w", encoding="utf-8") as f:
            f.write(text.replace(old, new))

    def test_both_toolchain_lines_name_tools_jsons_go(self):
        self.assert_agrees(self.SOURCE, "the repository")

    def test_a_stale_toolchain_line_is_named_with_both_versions(self):
        repo = self.copy_repo()
        self.assert_agrees(repo, "the witness, an unedited copy")
        pinned = go_pin(repo)
        self.assertNotEqual(pinned, self.STALE)
        self.edit(repo, "go.mod", f"\ntoolchain {pinned}\n", f"\ntoolchain {self.STALE}\n")
        self.assertEqual(
            stale_lines(repo),
            [f"go.mod says toolchain {self.STALE}, tools.json pins {pinned}: update the toolchain line with the bump"],
        )

    def test_a_missing_toolchain_line_is_named(self):
        repo = self.copy_repo()
        self.assert_agrees(repo, "the witness, an unedited copy")
        pinned = go_pin(repo)
        self.edit(repo, "gate/proofs/go.mod", f"\ntoolchain {pinned}\n", "\n")
        self.assertEqual(
            stale_lines(repo),
            [
                f"gate/proofs/go.mod has 0 toolchain lines, tools.json pins {pinned}: "
                "update the toolchain line with the bump"
            ],
        )


def exception_line(trace: str) -> str:
    """A formatted failure's exception line, as the canary's reader takes it (main._failure_blocks): the first line
    that is neither indented nor the traceback's header."""
    said = [line for line in trace.splitlines() if line and not line[0].isspace()]
    return next(line for line in said if line != "Traceback (most recent call last):")


class ToolchainLinesUnderACandidate(unittest.TestCase):
    def test_the_toolchain_line_tests_fail_under_a_go_move_only_by_their_pinned_pattern(self):
        # ToolchainLines reads the tree SOURCE names and names no Go version, so a candidate's tools.json can be put
        # under it; each of its tests fails by the pattern pin_tests.json holds for it.
        patterns = sort.load_pin_tests(pin_tests_text())
        with tempfile.TemporaryDirectory(prefix="canary-") as tmp:
            source = os.path.join(tmp, "candidate")
            for rel in ("tools.json", *GOMODS):
                os.makedirs(os.path.dirname(os.path.join(source, rel)), exist_ok=True)
                shutil.copyfile(os.path.join(REPO, rel), os.path.join(source, rel))
            path = os.path.join(source, "tools.json")
            with open(path, encoding="utf-8") as f:
                doc = json.load(f)
            go = next(tool for tool in doc["tools"] if tool["name"] == "go")
            self.assertNotEqual(go["version"], "go1.99.0")
            go["version"] = "go1.99.0"
            with open(path, "w", encoding="utf-8") as f:
                json.dump(doc, f)

            class Candidate(ToolchainLines):
                SOURCE = source

            result = unittest.TestResult()
            unittest.defaultTestLoader.loadTestsFromTestCase(Candidate).run(result)
        self.assertEqual(result.errors, [])
        failed = {test._testMethodName: exception_line(trace) for test, trace in result.failures}
        self.assertEqual(sorted(failed), list(LINE_NAMES), "each test had its chance under the candidate and failed")
        for name, said in sorted(failed.items()):
            with self.subTest(test=name):
                self.assertIn("tools.json pins go1.99.0", said)
                self.assertRegex(said, patterns[LINES + name])
