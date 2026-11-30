"""testlist: the Go and Python test ids of two revisions, compared (S1.1c-12 design note §4).

Run as `python3.15 -I -B <proof-worktree>/gate/bench/testlist.py <before-rev> <after-rev>` with the repo under test as
the working directory: its own tree's root goes first on sys.path, so `gate.bench.mutate` is the pinned tree's
(DA-10), while the worktrees are made from the repo under test. In each revision's worktree: `go test -list '.*'
./...` in the root module and in gate/proofs (a name line belongs to the next `ok` line's package: `go:<pkg>.<Test>`),
then every tracked gate/**/test_*.py loaded by unittest and walked to each `TestCase.id()` (`py:<id>`).

Exit 0: the lists are equal. Exit 1: one `testlist: - <id>` / `testlist: + <id>` line per id, removed first. Exit 2:
a listing could not be made (a go test -list that failed, an unparsable line, a module that does not import, a git or
worktree failure, an empty list at either side), or any other failure, as `testlist: <reason>`.
"""

import collections
import json
import os
import re
import signal
import sys
import tempfile
from collections.abc import Sequence

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))

from gate import term
from gate.bench import gorun, mutate
from gate.runner import env

GO_TIMEOUT_S = 900.0  # a cold build of every test binary of a module
PY_TIMEOUT_S = 300.0
GIT_TIMEOUT_S = 60.0
GO_MODULE_DIRS = (".", "gate/proofs")  # the repo's two Go modules, relative to the worktree's root
_GO_LIST_PACKAGE_LINE = re.compile(r"(ok|\?)\s+(\S+)(?:\s.*)?")
_GO_LIST_TEST_NAME = re.compile(r"[^\W\d]\w*")

# Run in the worktree as `python3.15 -I -B -c PY_LISTING_PROGRAM <result-file> <dotted>...`: -I keeps the working
# directory off sys.path, so the worktree's root goes first by hand. The result is a file, so a module printing at
# import cannot corrupt it.
PY_LISTING_PROGRAM = """\
import json, os, sys, unittest
sys.path.insert(0, os.getcwd())
loader = unittest.defaultTestLoader
ids, failed = [], []
def walk(suite):
    for test in suite:
        if isinstance(test, unittest.TestSuite):
            walk(test)
        elif isinstance(test, unittest.loader._FailedTest):
            failed.append(test.id())
        else:
            ids.append(test.id())
for name in sys.argv[2:]:
    try:
        walk(loader.loadTestsFromName(name))
    except BaseException as e:
        failed.append(f"{name}: {type(e).__name__}: {e}")
failed += [error.strip().splitlines()[-1] for error in loader.errors if error.strip()]
with open(sys.argv[1] + ".tmp", "w", encoding="utf-8") as f:
    json.dump({"ids": ids, "failed": failed}, f)
os.rename(sys.argv[1] + ".tmp", sys.argv[1])
"""


class Failure(Exception):
    """Exit 2: a listing could not be made."""


def diff_ids(before: Sequence[str], after: Sequence[str]) -> tuple[list[str], list[str]]:
    """The ids in `before` and not `after` (removed) and the reverse (added), each sorted; an id listed twice counts
    twice."""
    b, a = collections.Counter(before), collections.Counter(after)
    return sorted((b - a).elements()), sorted((a - b).elements())


def comparison_verdict(removed: Sequence[str], added: Sequence[str], go_n: int, py_n: int) -> tuple[int, list[str]]:
    """The exit code and lines of a comparison."""
    if not removed and not added:
        return 0, [f"testlist: {go_n} Go and {py_n} Python tests equal"]
    return 1, [*(f"testlist: - {i}" for i in sorted(removed)), *(f"testlist: + {i}" for i in sorted(added))]


def parse_go_list(text: str) -> list[str]:
    """The ids of `go test -list` output: each name line belongs to the package of the next `ok` line; a `?` line is
    a package with no test files. Anything else, or a name with no `ok` line after it, is a Failure."""
    ids: list[str] = []
    pending: list[str] = []
    for n, line in enumerate(text.splitlines(), 1):
        if m := _GO_LIST_PACKAGE_LINE.fullmatch(line):
            if m[1] == "?" and pending:
                raise Failure(f"go test -list: line {n}: {pending[0]} before a package with no test files")
            ids += [f"go:{m[2]}.{name}" for name in pending]
            pending = []
        elif _GO_LIST_TEST_NAME.fullmatch(line):
            pending.append(line)
        else:
            raise Failure(f"go test -list: unparsable line {n}: {line!r}")
    if pending:
        raise Failure(f"go test -list: {pending[0]} has no ok line")
    return ids


def _first_output_line(result: gorun.Result) -> str:
    if result.timed_out:
        return "killed by the wall clock"
    return (result.stderr.strip().splitlines() or result.stdout.strip().splitlines() or [""])[0]


def go_ids(wt: str, rev: str) -> list[str]:
    """Every Go test id of both modules in `wt`, with the gate's Go environment."""
    ids: list[str] = []
    for module in GO_MODULE_DIRS:
        argv = ["go", *(["-C", module] if module != "." else []), "test", "-list", ".*", "./..."]
        result = gorun.run(argv, cwd=wt, env={**os.environ, **env.PINNED, "PWD": wt}, timeout_s=GO_TIMEOUT_S)
        if result.exit != 0 or result.timed_out:
            where = "" if module == "." else f" in {module}"
            raise Failure(f"go test -list{where} at {rev}: exit {result.exit}: {_first_output_line(result)}")
        ids += parse_go_list(result.stdout)
    return ids


def py_ids(wt: str, rev: str) -> list[str]:
    """Every Python test id of the tracked gate/**/test_*.py modules in `wt`."""
    listed = gorun.run(["git", "ls-files", "-z", "--", "gate"], cwd=wt, timeout_s=GIT_TIMEOUT_S)
    if listed.exit != 0 or listed.timed_out:
        raise Failure(f"git ls-files at {rev}: exit {listed.exit}: {_first_output_line(listed)}")
    paths = sorted(
        p for p in listed.stdout.split("\0") if p.endswith(".py") and p.rsplit("/", 1)[-1].startswith("test_")
    )
    modules = [p.removesuffix(".py").replace("/", ".") for p in paths]
    with tempfile.TemporaryDirectory(prefix="testlist-") as tmp:  # never in the worktree: git status would see it
        out = os.path.join(tmp, "ids.json")
        argv = [mutate.PYTHON, "-I", "-B", "-c", PY_LISTING_PROGRAM, out, *modules]
        result = gorun.run(argv, cwd=wt, env={**os.environ, "PWD": wt}, timeout_s=PY_TIMEOUT_S)
        if result.exit != 0 or result.timed_out or not os.path.exists(out):
            raise Failure(f"the Python listing at {rev}: exit {result.exit}: {_first_output_line(result)}")
        with open(out, "rb") as f:
            data = json.loads(f.read().decode("utf-8", errors="replace"))
    if data["failed"]:
        raise Failure(f"the Python listing at {rev}: does not import: {sorted(data['failed'])[0]}")
    return [f"py:{i}" for i in data["ids"]]


def ids_at_revision(trees: mutate.Worktrees, rev: str) -> tuple[list[str], list[str]]:
    """The Go and the Python ids at `rev`; an empty list of either is a Failure."""
    wt = trees.at(rev, ())
    go, py = go_ids(wt, rev), py_ids(wt, rev)
    for name, ids in (("Go", go), ("Python", py)):
        if not ids:
            raise Failure(f"no {name} tests at {rev}")
    return go, py


def compare_revisions(before: str, after: str) -> tuple[int, list[str]]:
    with mutate.Worktrees() as trees:
        go_b, py_b = ids_at_revision(trees, before)
        go_a, py_a = ids_at_revision(trees, after)
    removed, added = diff_ids([*go_b, *py_b], [*go_a, *py_a])
    return comparison_verdict(removed, added, len(go_a), len(py_a))


def main(argv: Sequence[str]) -> int:
    signal.signal(signal.SIGCHLD, signal.SIG_DFL)
    term.install()
    try:
        if len(argv) != 2:
            raise Failure("usage: testlist.py <before-rev> <after-rev>")
        code, lines = compare_revisions(argv[0], argv[1])
    except (Failure, mutate.Internal) as e:
        code, lines = 2, [f"testlist: {e}"]
    except BaseException as e:  # every other failure, a stop included, is exit 2 with its reason
        print(f"testlist: internal error: {type(e).__name__}: {e}", flush=True)
        raise SystemExit(2) from e
    for line in lines:
        print(line, flush=True)
    return code


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
