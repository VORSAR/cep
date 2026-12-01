"""The apidiff row (design s3-3-1 §6.4; owner, 2026-11-07, S3.3's plan check decision 3 and design decision 7):
`go tool apidiff` compares each public package against the merge base with main and labels every change compatible
or incompatible. Red when a package has an incompatible change and api/exports.golden did not change against the
merge base (a signature changed without the law changing with it); every report is printed either way.

The tool takes one package per `-w`, and its exit code carries no verdict (0 on an incompatible change): the verdict
is read from its report text. With no merge base (a one-commit clone) the row passes and says so: nothing compared.
Arguments: package directories (".", "./io", …); GATE_COVERED counts the packages compared.
"""

import os
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))))

from gate.runner import rows
from gate.runner.git import git, merge_base  # one contract: "" with no base; this row then passes by decision

INCOMPATIBLE = "Incompatible changes:"
GOLDEN = os.path.join("api", "exports.golden")
TOOL_MODULE = os.path.join("gate", "proofs")  # the module that declares `tool golang.org/x/exp/cmd/apidiff`


def module_path(root: str = "") -> str:
    """The module path in root's go.mod (the repository's top level when root is empty)."""
    if not root:
        code, out = git("rev-parse", "--show-toplevel")
        root = out if code == 0 else "."
    try:
        with open(os.path.join(root, "go.mod"), encoding="utf-8") as f:
            for line in f:
                if line.startswith("module "):
                    return line.split()[1]
    except OSError:
        pass
    return ""


def joined_lines(text: str) -> str:
    """A multi-line report on one line, its lines joined by "; ", for a failure reason."""
    return "; ".join(line.strip() for line in text.splitlines() if line.strip())


def has_package(path: str) -> bool:
    """A directory with at least one non-test Go file: a package the merge base had."""
    try:
        return any(n.endswith(".go") and not n.endswith("_test.go") for n in os.listdir(path))
    except OSError:
        return False


def import_path(module: str, pkg: str) -> str:
    rel = pkg.removeprefix("./").strip("/")
    return module if rel in ("", ".") else f"{module}/{rel}"


def main(argv: list[str]) -> int:
    row_dir = rows.start()
    pkgs = argv[1:]
    if not pkgs:
        print("usage: apidiff.py <package dir>...", file=sys.stderr)
        return 2
    base = merge_base()
    if not base:
        print("apidiff: no merge base with main: nothing compared", flush=True)
        rows.covered(len(pkgs))
        return rows.finish([])
    module = module_path()
    # The tool is declared in gate/proofs/go.mod, not the engine's go.mod, so an embedder's module graph never
    # carries it (owner, 2026-11-11, S1.1c-1's design, 7); `go -C gate/proofs tool -n` builds it from that module and
    # prints its path. The binary is HEAD's, whatever the merge base declares.
    p = subprocess.run(
        ["go", "-C", TOOL_MODULE, "tool", "-n", "apidiff"], stdin=subprocess.DEVNULL, capture_output=True, text=True
    )
    if p.returncode != 0 or not p.stdout.strip():
        rows.covered(0)
        return rows.finish([f"go tool -n apidiff failed with exit {p.returncode}: {p.stderr.strip()}"])
    apidiff = p.stdout.split()[0]
    worktree = os.path.join(row_dir, "base")
    code, _ = git("worktree", "add", "--detach", worktree, base)
    if code != 0:
        rows.covered(0)
        return rows.finish([f"git worktree add at {base[:12]} failed with exit {code}"])
    try:
        failures: list[str] = []
        compared = 0
        _, changed = git("diff", "--name-only", base, "--", GOLDEN)
        golden_changed = bool(changed)
        base_module = module_path(worktree)
        if base_module and base_module != module:
            # every import path changed: a stated incompatible change the owner passes on purpose, never a tool failure
            # (S3.3-1's break-it L3); the golden names packages, not paths, so it is no waiver here
            print(f"apidiff: module renamed from {base_module} to {module}: every import path changed", flush=True)
            rows.covered(len(pkgs))
            return rows.finish(
                [f"module renamed from {base_module} to {module}: every public import path changed (incompatible)"]
            )
        for pkg in pkgs:
            ip = import_path(module, pkg)
            name = ip.replace("/", "_")
            export = os.path.join(row_dir, f"{name}.export")
            out, err = os.path.join(row_dir, f"{name}.base.out"), os.path.join(row_dir, f"{name}.base.err")
            if not has_package(os.path.join(worktree, pkg)):
                print(f"apidiff: {ip}: new package (absent at the merge base): compatible", flush=True)
                compared += 1
                continue
            if not has_package(
                pkg
            ):  # removed at HEAD: an incompatible change, not a tool failure (S3.3-1's break-it S4)
                print(f"apidiff: {ip}: package removed at HEAD: incompatible", flush=True)
                # not counted as covered: the row's scope is the packages at HEAD (the runner checks the two agree)
                if not golden_changed:
                    failures.append(
                        f"incompatible API change in {ip}: the package was removed without {GOLDEN} changing"
                    )
                continue
            with open(out, "wb") as o, open(err, "wb") as e:
                code = subprocess.run(
                    [apidiff, "-w", export, ip], cwd=worktree, stdin=subprocess.DEVNULL, stdout=o, stderr=e
                ).returncode
            if code != 0:
                failures.append(
                    f"{ip}: apidiff -w at the merge base failed with exit {code}: {rows.read_text(err).strip()}"
                )
                continue
            out = os.path.join(row_dir, f"{name}.out")
            err = os.path.join(row_dir, f"{name}.err")
            code = rows.run_tool([apidiff, export, ip], out, err)
            if code != 0:  # a package that does not build at HEAD: an empty report would read as "(no change)"
                failures.append(f"{ip}: apidiff at HEAD failed with exit {code}: {joined_lines(rows.read_text(err))}")
                continue
            report = rows.read_text(out)
            compared += 1
            print(f"apidiff: {ip}:\n{report.strip() or '(no change)'}", flush=True)
            if INCOMPATIBLE in report and not golden_changed:
                # the runner keeps a reason's first line only: the whole report goes on it (QA's second lane, F2)
                failures.append(f"incompatible API change in {ip} without {GOLDEN} changing: {joined_lines(report)}")
        rows.covered(compared)
        return rows.finish(sorted(failures))
    finally:
        git("worktree", "remove", "--force", worktree)


if __name__ == "__main__":
    sys.exit(main(sys.argv))
