"""The installer tests' shared base: a world with an archive path and a cache, main run on it, and a one-tool pin."""

import io
import os

from gate.toolchain import install, manifest
from gate.toolchain.tests import support
from gate.toolchain.tests.support import Member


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
