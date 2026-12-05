"""The test ledger: the sidecar, its view, the maps and every commit of a range agree.

    python3.15 -I -B <proof-worktree>/gate/bench/testledger.py --slice <k>/<N> <base> <head>

run with the repository under test as the working directory. Pure checks over parsed inputs, and an adapter of git.
Exit 0 all hold; 1 one finding per line; 2 an input it cannot read (sidecar, map, plant file, slice result, a Go
proof line) or a git, worktree or tool failure. Every line starts `testledger: `.
"""

import argparse
import dataclasses
import os
import re
import signal
import sys
from collections.abc import Sequence

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))

from gate import term
from gate.bench import gorun

GIT_TIMEOUT_S = 60.0
SLICE = re.compile(r"([1-9][0-9]*)/([1-9][0-9]*)")
PREFIX = "testledger: "
SIDECAR = "docs/sprints/s1-1c-13-tests.json"
TABLE = "docs/sprints/s1-1c-13-tests.md"
TOPICS = "gate/testtopics.json"
MAPS = "docs/sprints/s1-1c-13-renames/"
PLANTS = "docs/sprints/s1-1c-13-plants/"
# The history set: git pathspecs of the files that record the past; a leftover there is never a finding.
HISTORY = (
    ":(glob)docs/sprints/s[0-9]*.md",
    ":(glob)docs/sprints/s[0-9]*.json",
    ":(glob)docs/sprints/s[0-9]*/**",
    "docs/sprints/history.md",
    "docs/sprints/decisions.md",
    ":(glob)docs/reviews/**",
)
# Python check helpers: a call to one is an assertion unit, red when it raises its exception at the unit's line.
# (resolved callee, exception class); a helper added here is a law-reviewed change.
CHECK_HELPERS = (("gate.wait.until", "gate.wait.WaitTimeout"), ("gate.wait.get", "gate.wait.WaitTimeout"))
PROOF_KINDS = ("astequal: touched ", "astequal: added ", "astequal: kept ", "astequal: computation ")
_ID = r"go:[^\s:]+"
_PLACE = r"[^\s:,]+:[1-9][0-9]*"
_SPAN = r"[^\s:,]+:[1-9][0-9]*-[1-9][0-9]*"
_TAIL = rf"(?: reported in ({_SPAN}(?:,{_SPAN})*))?"
_MARK = r"(?: \((example output|whole test)\))?"
_UNIT_LINE = re.compile(rf"astequal: (touched|added) ({_ID}) ({_PLACE}){_TAIL}{_MARK}")
_KEPT_LINE = re.compile(
    rf"astequal: kept ({_ID}) ({_PLACE}) as ({_PLACE}(?:,{_PLACE})*){_TAIL}( \(before the first change\))?{_MARK}"
)
_COMPUTATION_LINE = re.compile(
    rf"astequal: computation ({_ID}): ([1-9][0-9]*) statements that are not assertions differ"
)
_DEFERRED_LINE = re.compile(
    rf"astequal: rows {_ID} -> {_ID}: race-repeat count=([1-9][0-9]*) tiers=\[([^\]\s]+(?: [^\]\s]+)*)\] "
    r"deferred: (\S+) has no --repeat row yet; the next commit registers one"
)


class Unreadable(Exception):
    """An input the ledger cannot read: exit 2."""


@dataclasses.dataclass(frozen=True)
class UnitLine:
    """One `touched`, `added` or `kept` line of the Go proof: an assertion unit at `place` (`<file>:<line>`) of the
    test `test`; a kept unit's same-text after places in `kept_as`; the report spans of an assertion helper with no
    t.Helper() in `spans` (`<file>:<from>-<to>`); `mark` "", "example output" or "whole test"."""

    kind: str
    test: str
    place: str
    kept_as: tuple[str, ...] = ()
    spans: tuple[str, ...] = ()
    before_first_change: bool = False
    mark: str = ""


@dataclasses.dataclass(frozen=True)
class Computation:
    """A group whose statement sequence differs: its first test, and the count of differing statements."""

    test: str
    n: int


@dataclasses.dataclass(frozen=True)
class Deferral:
    """A first move into a package with no --repeat row yet: the next commit must register one over ./<to>."""

    to: str
    count: int
    tiers: tuple[str, ...]


@dataclasses.dataclass(frozen=True)
class ProofLines:
    units: tuple[UnitLine, ...]
    computations: tuple[Computation, ...]
    deferrals: tuple[Deferral, ...]


def parse_proof_lines(text: str) -> ProofLines:
    """The Go proof's lines the ledger matches plants and deferrals against: each line starting `astequal: touched `,
    `added `, `kept ` or `computation `, or starting `astequal: rows ` and holding ` deferred: `, must parse whole,
    else Unreadable; any other line is not the ledger's (a literal holding "kept" included)."""
    units: list[UnitLine] = []
    computations: list[Computation] = []
    deferrals: list[Deferral] = []
    for line in text.splitlines():
        if line.startswith("astequal: rows ") and " deferred: " in line:
            m = _DEFERRED_LINE.fullmatch(line)
            if m is None:
                raise Unreadable(f'proof line "{line}" does not parse')
            deferrals.append(Deferral(m[3], int(m[1]), tuple(m[2].split(" "))))
        elif not line.startswith(PROOF_KINDS):
            continue
        elif m := _UNIT_LINE.fullmatch(line):
            units.append(UnitLine(m[1], m[2], m[3], spans=_split(m[4]), mark=m[5] or ""))
        elif m := _KEPT_LINE.fullmatch(line):
            units.append(
                UnitLine(
                    "kept",
                    m[1],
                    m[2],
                    kept_as=_split(m[3]),
                    spans=_split(m[4]),
                    before_first_change=bool(m[5]),
                    mark=m[6] or "",
                )
            )
        elif m := _COMPUTATION_LINE.fullmatch(line):
            computations.append(Computation(m[1], int(m[2])))
        else:
            raise Unreadable(f'proof line "{line}" does not parse')
    return ProofLines(tuple(units), tuple(computations), tuple(deferrals))


def _split(joined: str | None) -> tuple[str, ...]:
    return () if joined is None else tuple(joined.split(","))


def slice_bounds(k: int, n_slices: int, n: int) -> tuple[int, int]:
    """The k-th of n_slices even slices of n commits, 1-based: commits i … j-1."""
    return (k - 1) * n // n_slices, k * n // n_slices


def decision_slug(heading: str) -> str:
    """A heading's anchor as GitHub writes it: lower-cased, every character but a letter, a digit, a space, `-` and
    `_` dropped, each space made `-`."""
    kept = "".join(c for c in heading.lower() if c.isalnum() or c in " -_")
    return kept.replace(" ", "-")


def range_shas(repo: str, base: str, head: str) -> list[str]:
    """The commits of <base>..<head>, indexed 0 … n-1 in first-parent order, oldest first."""
    argv = ["git", "rev-list", "--reverse", "--first-parent", f"{base}..{head}"]
    result = gorun.run(argv, cwd=repo, timeout_s=GIT_TIMEOUT_S)
    if result.exit != 0 or result.timed_out:
        first = (result.stderr.strip().splitlines() or ["killed by the wall clock" if result.timed_out else ""])[0]
        raise Unreadable(f"git rev-list {base}..{head}: exit {result.exit}: {first}")
    return result.stdout.split()


def main(argv: Sequence[str]) -> int:
    """The repository under test is the working directory."""
    signal.signal(signal.SIGCHLD, signal.SIG_DFL)
    term.install()
    try:
        ap = argparse.ArgumentParser(prog="testledger.py", exit_on_error=False)
        ap.add_argument("--slice", required=True)
        ap.add_argument("base")
        ap.add_argument("head")
        args = ap.parse_args(list(argv))
        m = SLICE.fullmatch(args.slice)
        if m is None or int(m[1]) > int(m[2]):
            raise Unreadable(f"--slice {args.slice}: not <k>/<N> with 1 <= k <= N")
        i, j = slice_bounds(int(m[1]), int(m[2]), len(range_shas(os.getcwd(), args.base, args.head)))
    except Unreadable as e:
        print(f"{PREFIX}error: {e}", flush=True)
        return 2
    except BaseException as e:  # every other failure, a stop included, is exit 2 with its reason, never exit 1
        print(f"{PREFIX}error: internal error: {type(e).__name__}: {e}", flush=True)
        raise SystemExit(2) from e
    print(f"{i}:{j}", flush=True)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
