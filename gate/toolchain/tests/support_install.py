"""The installer tests' shared bases: a world with an archive path and a cache, main run on it, and a one-tool pin; and
what a test of `exec` needs besides: a stand-in for the pinned interpreter, and an execv that records its calls."""

import io
import os
from collections.abc import Callable

from gate.toolchain import install, manifest
from gate.toolchain.tests import support
from gate.toolchain.tests.support import Member

UNREACHABLE = "file:///no/such/archive.tar.gz"


def pin_stand_in_interpreter(repo: str, cache: str, source: bytes, exec_sha256: dict[str, str] | None = None) -> str:
    """Write a tools.json that pins only the gate's interpreter, and a cache holding `source` as that python3.15;
    `exec_sha256` replaces the pinned digests, `source`'s own by default. Returns the interpreter's absolute path."""
    entry = support.tool_entry(
        "unused",
        name="python",
        version="3.15.2",
        command="python3.15",
        exec_sha256=exec_sha256 or {"bin/python3.15": support.sha256(source)},
        pinned="ab" * 32,
        url=UNREACHABLE,
    )
    support.write_tools(repo, [entry])
    path = os.path.join(cache, f"python-3.15.2-{'ab' * 6}", "bin", "python3.15")
    os.makedirs(os.path.dirname(path))
    with open(path, "wb") as f:
        f.write(source)
    os.chmod(path, 0o555)
    return path


class InstallTest(support.ToolchainTest):
    def setUp(self) -> None:
        super().setUp()
        self.archive = os.path.join(self.world, "demo.tar.gz")
        self.environ = {"VORSAR_CEP_TOOLS_CACHE": self.cache, "HOME": self.world}

    def run_main(self, *argv: str, **seams) -> tuple[int, list[str]]:
        out = io.StringIO()
        code = install.main(list(argv), repo=self.repo, environ=self.environ, out=out, **seams)
        return code, out.getvalue().splitlines()

    def pin(self, members: list[Member], **fields) -> str:
        """Write the archive and a one-tool tools.json; return the tool's final directory."""
        support.write_archive(self.archive, members)
        entry = support.tool_entry(self.archive, **fields)
        support.write_tools(self.repo, [entry])
        digest = entry["platforms"][manifest.platform_key()]["archive_sha256"]
        return os.path.join(self.cache, f"{entry['name']}-{entry['version']}-{digest[:12]}")

    def assert_refused(self, code: int, lines: list[str], *needles: str) -> None:
        self.assertEqual(code, 2, lines)
        self.assertEqual(lines[-2:], ["GATE FAILED", "exit: 2"])
        text = "\n".join(lines[:-2])
        for needle in needles:
            self.assertIn(needle, text)


# What a test of exec_gate needs: the pinned interpreter in the cache and an execv that records its calls.
class Exec(InstallTest):
    INTERPRETER = b"#!the pinned interpreter, never really run in this test class\n"

    def pin_python(self, *, exec_sha256: dict[str, str] | None = None) -> str:
        """A cache holding only the gate's interpreter; returns the absolute path of the interpreter."""
        return pin_stand_in_interpreter(self.repo, self.cache, self.INTERPRETER, exec_sha256)

    def recorder(self) -> tuple[list[tuple[str, list[str]]], Callable[[str, list[str]], None]]:
        """The calls made so far, and an execv that adds its path and argv to them and returns."""
        calls: list[tuple[str, list[str]]] = []
        return calls, lambda path, argv: calls.append((path, argv))
