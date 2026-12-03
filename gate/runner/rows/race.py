"""The race row (owner, 2026-11-05: pulled forward from S3.2b): `go test -race -json`, with cgo on for this row alone,
because the race detector needs it on Linux (ADR-0015 §3.6, residue item 9: the C compiler is unpinned).

It is judged as the unit row is: a data race fails the test it happened in, which is named; a skip, a build failure
or no test at all fails too. --repeat=N runs every test N times (go test's -count): the nightly race-stress rows.
N is a whole number from 1 to 999999999 in ASCII digits with no sign, space, underscore or leading zero (covered.py's
grammar for a count). --timeout=Nm is go test's -timeout in whole minutes, N from 1 to 999 in the same grammar and
the unit `m` alone (S1.1c-11): a race-stress row may name its own, chosen from a measured run of its package.
With --repeat and no --timeout, go test gets -timeout 25m (its 10m default spans all N runs, so 20 overran); with
neither, go's default stands. Any other value, and any other argument that starts with a dash, is a usage failure
before go runs. go's -timeout bounds one test binary; test_rows_go pins each race-stress row's go timeout, with
cmd/go's kill margin and a build-and-report headroom, inside its timeout_s. race-stress runs in a nightly job of its
own (S1.1c-11), not beside the fuzz rows, so its run time depends only on --repeat and the runner: revisit 25m if
either changes.
Arguments are package patterns, by default `./...`.

Several registry rows may run this wrapper without --repeat, each over its own packages, so the race detector's
work can be divided between jobs. A go pattern cannot exclude a package, so such a row names its packages one by
one, and a package added to the tree would be in none of them. A run without --repeat therefore checks, before go
test starts, that every package of `./...` is in the patterns of exactly one of those rows, and fails naming each
package that none of them runs or that two of them run. The rows are the tracked registry's (gate/registry.json),
whatever registry the run itself was given, and their patterns are expanded by `go list` as the runner expands a
`go` scope. A registry that cannot be read and a `go list` that fails are failures too. A row with --repeat runs
its packages again on top of that and is neither checked nor counted. So at least one row without --repeat must
exist, or no run would make the check: test_rows_go pins the registry's rows without --repeat by id.
"""

import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))))

from gate.runner import jsonstream, registry, rows
from gate.runner.rows import unit

STRESS_TIMEOUT_MIN = 25  # go test's -timeout under --repeat with no --timeout; test_rows_go pins it like the rest
STRESS_TIMEOUT = f"{STRESS_TIMEOUT_MIN}m"
COUNT = re.compile(r"[1-9][0-9]{0,8}")  # --repeat's N: covered.py's grammar for a count
MINUTES = re.compile(r"([1-9][0-9]{0,2})m")  # --timeout's Nm: the count's grammar, at most 999 minutes
REGISTRY = "gate/registry.json"
WRAPPER = "gate/runner/rows/race.py"  # the command argument that marks a registry row as one running this wrapper
REPEAT = "--repeat="
WHOLE_TREE = ("./...",)
NOT_A_PACKAGE = ("no Go files", "matched no packages")  # the runner's rule for a `go` scope (gate/runner/scope.py)
# A package joins a race row in three places: go test runs the command's packages, the runner counts the
# expected_scope's, and the row's instrument pins that scope.
UNRACED = (
    "no race row runs it: add it to one race row's command and expected_scope in gate/registry.json, "
    "and to that row's instrument in gate/law.json"
)


class ListFailed(Exception):
    """`go list` could not say which packages some patterns match."""


def is_real(entry: dict) -> bool:
    """Whether a `go list -e -json` entry is a package the runner's `go` scope would count."""
    path = entry.get("ImportPath", "")
    if path in (".", "..") or path.startswith(("./", "../")):
        return False
    error = entry.get("Error") or {}
    return not any(text in error.get("Err", "") for text in NOT_A_PACKAGE)


def plain_rows() -> tuple[dict[str, tuple[str, ...]], list[str]]:
    """The package patterns of each registry row that runs this wrapper without --repeat, by row id, and a failure
    line if the registry cannot be read: without it nothing says which packages another row runs. A row's patterns
    are its command's arguments after the wrapper that start with no dash; a row naming none runs the whole tree."""
    try:
        loaded = registry.load(REGISTRY)
    except registry.RegistryError as e:
        return {}, [str(e) if REGISTRY in str(e) else f"{REGISTRY}: {e}"]
    found: dict[str, tuple[str, ...]] = {}
    for row in loaded:
        if WRAPPER in row.command and not any(arg.startswith(REPEAT) for arg in row.command):
            after = row.command[row.command.index(WRAPPER) + 1 :]
            found[row.id] = tuple(arg for arg in after if not arg.startswith("-")) or WHOLE_TREE
    return found, []


def list_packages(patterns: tuple[str, ...], stem: str) -> set[str]:
    """The import paths of the real packages `patterns` match, from `go list`, whose output goes to `stem`'s
    files."""
    out, err = f"{stem}.stdout", f"{stem}.stderr"
    code = rows.run_tool(["go", "list", "-e", "-json", *patterns], out, err)
    what = f"go list {' '.join(patterns)}"
    if code != 0:
        raise ListFailed(f"{what}: exit {code}: {' '.join(rows.read_text(err).split())}")
    try:
        with open(out, "rb") as f:
            entries = jsonstream.parse(f.read())
    except ValueError as e:
        raise ListFailed(f"{what}: unreadable output: {e}") from None
    return {entry.get("ImportPath", "") for entry in entries if is_real(entry)}


def wrongly_raced(row_dir: str) -> list[str]:
    """One failure line for each package of the tree that is not in exactly one plain race row's patterns, sorted;
    or the lines saying why that could not be worked out. [] when every package is raced by exactly one row."""
    plain, failures = plain_rows()
    if failures:
        return failures
    listings: dict[tuple[str, ...], set[str]] = {}
    for n, patterns in enumerate(sorted({WHOLE_TREE, *plain.values()})):
        try:
            listings[patterns] = list_packages(patterns, os.path.join(row_dir, f"packages.{n}"))
        except ListFailed as e:
            failures.append(str(e))
    if failures:
        return failures
    found: list[str] = []
    for package in sorted(listings[WHOLE_TREE]):
        runners = sorted(row for row, patterns in plain.items() if package in listings[patterns])
        if not runners:
            found.append(f"{package}: {UNRACED}")
        elif len(runners) > 1:
            found.append(f"{package}: rows {' and '.join(runners)} each run it: leave it in one row's packages")
    return found


def main(argv: list[str]) -> int:
    row_dir = rows.start()
    out, err = os.path.join(row_dir, "test.json"), os.path.join(row_dir, "test.stderr")
    repeat, minutes, patterns = 1, None, []
    stress = False
    for arg in argv[1:]:
        if arg.startswith("--repeat="):  # -count, and the stress timeout unless --timeout names one
            value = arg.removeprefix("--repeat=")
            if not COUNT.fullmatch(value):  # int() alone takes '+3', ' 3' or '1_0'; go test exits 2 at 2**63
                rows.covered(0)
                return rows.finish([f"usage: --repeat=N with N a whole number from 1 to 999999999, not {value!r}"])
            repeat, stress = int(value), True
        elif arg.startswith("--timeout="):
            value = arg.removeprefix("--timeout=")
            m = MINUTES.fullmatch(value)
            if m is None:  # 0m would turn go's timeout off; 999999999m overflows go's duration
                rows.covered(0)
                return rows.finish(
                    [f"usage: --timeout=Nm with N a whole number of minutes from 1 to 999, not {value!r}"]
                )
            minutes = int(m.group(1))
        elif arg.startswith("-"):  # no package pattern starts with a dash: `--repeat 20` or a go flag
            rows.covered(0)
            return rows.finish([f"usage: {arg!r} is not a package pattern, --repeat=N or --timeout=Nm"])
        else:
            patterns.append(arg)
    if not stress:  # before go test starts: a package nobody races must not wait for a long run to be named
        misplaced = wrongly_raced(row_dir)
        if misplaced:
            rows.covered(0)
            return rows.finish(misplaced)
    if minutes is None and stress:
        minutes = STRESS_TIMEOUT_MIN
    timeout = [] if minutes is None else ["-timeout", f"{minutes}m"]
    os.environ["CGO_ENABLED"] = "1"  # this row's own go only: every other row keeps the pinned 0
    command = ["go", "test", "-race", "-json", f"-count={repeat}", *timeout, *(patterns or ["./..."])]
    code = rows.run_tool(command, out, err)
    failures, packages = unit.judge(out, code)
    rows.covered(len(packages))
    return rows.finish(sorted(failures))


if __name__ == "__main__":
    sys.exit(main(sys.argv))
