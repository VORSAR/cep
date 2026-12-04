"""The fuzz row: run each listed Go fuzz target for a while, keep what crashes.

Each listed file holds one or more `Fuzz*` targets. Each target runs for GATE_FUZZTIME (default 10m) through the
pinned go. A crash fails the row naming the file and the target; go writes the crashing input under the package's
testdata/fuzz/<Target>/, and the row copies it into crashers/ in its own directory, which CI uploads. The owner
commits a crasher as a regression test, and it blocks every run from then on (advisory aging, as decided for now).
GATE_COVERED counts the targets run.

The seed check, `seed_failures`, is not part of the row: a test runs it over the tracked tree. go reads a target's
seeds only from testdata/fuzz/<Target>/, so every such directory must name a fuzz target go lists in its package; a
target renamed without its directory would leave the seeds unread while the row stays green.
"""

import os
import re
import shutil
import subprocess
import sys
from collections.abc import Mapping, Sequence

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))))

from gate.runner import rows

TARGET = re.compile(r"^func (Fuzz\w*)\(", re.M)
SEED_DIR = re.compile(r"(?:(.+)/)?testdata/fuzz/([^/]+)/[^/]+")  # <package dir>/testdata/fuzz/<Target>/<seed file>
LISTED_NAME = re.compile(r"Fuzz\w*")
LIST_PACKAGE_LINE = re.compile(r"(ok|\?)\s+\S+(?:\s.*)?")  # go test's closing line for a package
NO_SEEDS = "testdata/fuzz: no tracked seed directory; a check of zero directories is a failure"


def targets(path: str) -> list[str]:
    return TARGET.findall(rows.read_text(path))


def seed_targets(tracked: Sequence[str]) -> dict[str, set[str]]:
    """The package directory ("." for the root) of each tracked seed file, and the targets its directories name."""
    seeds: dict[str, set[str]] = {}
    for path in tracked:
        if m := SEED_DIR.fullmatch(path):
            seeds.setdefault(m[1] or ".", set()).add(m[2])
    return seeds


def _package(pkg_dir: str) -> str:
    return "." if pkg_dir == "." else f"./{pkg_dir}"


def missing_targets(seeds: Mapping[str, set[str]], listed: Mapping[str, set[str]]) -> list[str]:
    """One line per seed directory whose target its package does not list, sorted.

    go reads a target's seeds only from the directory named for it, so such a directory is never read.
    """
    lines = []
    for pkg_dir, names in seeds.items():
        for name in names - listed.get(pkg_dir, set()):
            seed_dir = f"testdata/fuzz/{name}" if pkg_dir == "." else f"{pkg_dir}/testdata/fuzz/{name}"
            lines.append(
                f"{seed_dir}: no fuzz target {name} in {_package(pkg_dir)}; rename the seed directory with its target"
            )
    return sorted(lines)


def listed_names(stdout: str) -> set[str]:
    """The fuzz targets `go test -list '^Fuzz'` printed for one package: the names before its `ok` line.

    A `?` line closes a package with no test files, which lists none. Any other line, or a name with no closing line
    after it, raises ValueError: a listing read wrongly could hide a target or invent one.
    """
    names: set[str] = set()
    closed = False
    for n, line in enumerate(stdout.splitlines(), 1):
        if closed:
            raise ValueError(f"line {n} after the package's closing line: {line!r}")
        if LIST_PACKAGE_LINE.fullmatch(line):
            if line.startswith("?") and names:
                raise ValueError(f"line {n}: a package with no test files after the names {sorted(names)}")
            closed = True
        elif LISTED_NAME.fullmatch(line):
            names.add(line)
        else:
            raise ValueError(f"line {n} is not a fuzz target name: {line!r}")
    if not closed:
        raise ValueError("no closing ok line")
    return names


def _reason(stderr_path: str, stdout_path: str) -> str:
    """go's first line that says what went wrong: its `# <package>` headers only name the package."""
    for path in (stderr_path, stdout_path):
        for line in rows.read_text(path).splitlines():
            if line.strip() and not line.startswith("# "):
                return line.strip()
    return "no output"


def seed_failures(root: str, tracked: Sequence[str], out_dir: str, env: Mapping[str, str]) -> list[str]:
    """Every tracked seed directory under `root` against the fuzz targets go lists in its package, sorted.

    The names come from `go test -list '^Fuzz' ./<dir>` (one run per package that has seeds, in `root`, with `env`,
    its output in files under `out_dir`), never from reading the source, where a test can hold a fuzz target as a
    fixture's text. A package go cannot list is a failure line naming go's reason. No seed directory at all is a
    failure too: a check that saw nothing proves nothing.
    """
    seeds = seed_targets(tracked)
    if not seeds:
        return [NO_SEEDS]
    failures = []
    listed: dict[str, set[str]] = {}
    for i, pkg_dir in enumerate(sorted(seeds)):
        pkg = _package(pkg_dir)
        out, err = os.path.join(out_dir, f"list-{i}.stdout"), os.path.join(out_dir, f"list-{i}.stderr")
        # The child stays in this process group, as every row's tool does, so the runner's watchdog reaches it.
        with open(out, "wb") as o, open(err, "wb") as e:
            argv = ["go", "test", "-list", "^Fuzz", pkg]
            code = subprocess.run(
                argv, cwd=root, env=dict(env), stdin=subprocess.DEVNULL, stdout=o, stderr=e
            ).returncode
        if code != 0:
            failures.append(f"{pkg}: go test -list exit {code}: {_reason(err, out)}")
            continue
        try:
            listed[pkg_dir] = listed_names(rows.read_text(out))
        except ValueError as exc:
            failures.append(f"{pkg}: go test -list: {exc}")
    return sorted(failures + missing_targets({d: seeds[d] for d in listed}, listed))


def main() -> int:
    row_dir = rows.start()
    fuzztime = os.environ.get("GATE_FUZZTIME", "10m")
    files = [rows.show(p) for p in rows.read_list(os.path.join(row_dir, "files.nul"))]
    failures = []
    count = 0
    for rel in files:
        pkg = "./" + os.path.dirname(rel)
        for target in targets(rel):
            count += 1
            out = os.path.join(row_dir, f"{target}.stdout")
            argv = ["go", "test", "-run", "^$", "-fuzz", f"^{target}$", "-fuzztime", fuzztime, pkg]
            code = rows.run_tool(argv, out, os.path.join(row_dir, f"{target}.stderr"))
            found = os.path.join(os.path.dirname(rel), "testdata", "fuzz", target)
            if code != 0:
                if os.path.isdir(found):
                    shutil.copytree(found, os.path.join(row_dir, "crashers", target), dirs_exist_ok=True)
                failures.append(f"{rel}: {target} crashed: see crashers/")
    if not failures:
        rows.covered(count)
    return rows.finish(failures)


if __name__ == "__main__":
    sys.exit(main())
