"""The parity tests' shared harness: a cache of fake tools pinned exactly as they stand, and the check run on it."""

import hashlib
import os
import sys

from gate.toolchain import manifest, parity
from gate.toolchain.tests import support

ARCHIVE_DIGEST = "ab" * 32
RECOVER = "run make clean-tools tools"
RUN_ID = "20261114T000000Z-000000"  # the run a check names in a hand-off it writes


def reasons_of(outcome: parity.Outcome) -> list[str]:
    """An Outcome's reasons as a list."""
    return list(outcome.reasons)


def python_script(body: str) -> bytes:
    return f"#!{sys.executable} -IB\n{body}\n".encode()


def prints(line: str, marker: str | None = None) -> bytes:
    """A tool that prints one line; with a marker, it also leaves a file behind when it runs."""
    touch = f"open({marker!r}, 'a').close()\n" if marker else ""
    return python_script(f"{touch}print({line!r})")


def tree_by_hand(files: dict[str, bytes], kind: str = "x") -> str:
    """The tree digest's lines written out for a tree of read-only files, executable (x) or plain (f)."""
    directories = {"/".join(path.split("/")[:i]) for path in files for i in range(1, path.count("/") + 1)}
    entries = {d: f"d {d} -\n".encode() for d in directories}
    entries |= {path: f"{kind} {path} {support.sha256(data)}\n".encode() for path, data in files.items()}
    return hashlib.sha256(b"".join(line for _, line in sorted(entries.items()))).hexdigest()


def write_file(path: str, data: bytes, mode: int = 0o555) -> None:
    os.makedirs(os.path.dirname(path), exist_ok=True)
    if os.path.exists(path):
        os.chmod(path, 0o755)
    with open(path, "wb") as f:
        f.write(data)
    os.chmod(path, mode)


class ParityTest(support.ToolchainTest):
    def setUp(self) -> None:
        super().setUp()
        self.env = {"PATH": os.defpath}
        self.scratch = os.path.join(self.world, "parity")
        os.makedirs(self.scratch)

    def home(self, name: str) -> str:
        return os.path.join(self.cache, f"{name}-1.0-{ARCHIVE_DIGEST[:12]}")

    def tool(
        self,
        name: str = "go",
        *,
        source: bytes | None = None,
        version_line: str | None = None,
        files: dict[str, bytes] | None = None,
        path_dir: str = "bin",
    ) -> manifest.Tool:
        """Put a fake tool in the cache, pinned exactly as it stands, with its bin directory on PATH."""
        version_line = version_line or f"{name} 1.0"
        rel = os.path.normpath(os.path.join(path_dir, name))
        tree = {rel: prints(version_line) if source is None else source, **(files or {})}
        home = self.home(name)
        for path, data in tree.items():
            write_file(os.path.join(home, path), data)
        write_file(os.path.join(home, ".complete"), f"{ARCHIVE_DIGEST}\n".encode(), 0o444)
        self.env["PATH"] = os.pathsep.join([os.path.normpath(os.path.join(home, path_dir)), self.env["PATH"]])
        return manifest.Tool(
            name=name,
            version="1.0",
            command=name,
            path_dir=path_dir,
            version_argv=(rel, "--version"),
            version_line=version_line,
            url="file:///unused",
            archive_sha256=ARCHIVE_DIGEST,
            strip=f"{name}/",
            exec_sha256={path: support.sha256(data) for path, data in tree.items()},
            tree_sha256=tree_by_hand(tree),
        )

    def outside(self, name: str, data: bytes) -> str:
        """An executable outside the cache."""
        path = os.path.join(self.world, "elsewhere", name)
        write_file(path, data)
        return path

    def check(self, *tools: manifest.Tool, full_tree: bool = False) -> list[str]:
        return reasons_of(
            parity.check(
                list(tools),
                self.cache,
                self.env,
                full_tree=full_tree,
                spawn=parity.popen,
                scratch=self.scratch,
                run_id=RUN_ID,
                handoff_in=None,
            )
        )
