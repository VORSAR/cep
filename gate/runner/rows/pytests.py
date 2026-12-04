"""The pytests rows: the gate's tracked test modules, each in its own process under the pinned CPython.

Before running, a row looks for test files that would silently never run: a misnamed module, a stray file under a
tests directory, an untracked module, a module in a directory without __init__.py, and a tracked module that no
row runs. Each one fails, naming the file. GATE_COVERED counts the modules that passed.

Several registry rows may run this wrapper, each over its own scope, so the modules can run in more than one job.
Every tracked test module under gate/ must be in the scope of exactly one row: one running this wrapper, or, for a
module directly in gate/proofs/drivers/, one running the proofs wrapper. Each row checks that for all of them
together: it takes its own scope as the runner expanded it and reads the other rows' scopes from gate/registry.json
(gate/runner/rows/scopes.py), so a row that is removed or narrowed is red in the rows that remain, and a module that
two rows run is red in each of them, naming the rows. The proofs rows run at fewer tiers than these, so a driver
that no proofs row lists is red here as well.

The other rows' scopes are the tracked registry's, whatever registry the run itself was given: a run under another
registry is checked against the tracked one's rows, not its own. When the registry or one of those scopes cannot
be read, that is the failure, and no module is named as run by no row or by two: which row runs it is not known.
"""

import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))))

from gate.runner import rows
from gate.runner.rows import scopes

PYTHON = "python3.15"
ALLOWED_IN_TESTS = frozenset({"__init__.py", "support.py"})
SUPPORT_MODULE = re.compile(r"support_[a-z][a-z0-9]*(?:_[a-z0-9]+)*\.py")  # support_<topic>.py, the topic in snake case
WRAPPER = "gate/runner/rows/pytests.py"  # the command argument that marks a registry row as one running this wrapper


def tracked_under_gate(row_dir: str) -> set[str]:
    out, err = os.path.join(row_dir, "tracked.stdout"), os.path.join(row_dir, "tracked.stderr")
    code = rows.run_tool(["git", "ls-files", "-z", "--", "gate"], out, err)
    if code != 0:
        raise OSError(f"git ls-files: exit {code}: {rows.read_text(err).strip()}")
    return {rows.show(path) for path in rows.read_list(out)}


def wrongly_run(path: str, scoped: list[str], proofs: list[str]) -> list[str]:
    """The failure of a tracked test module that is not run exactly once: by one of `scoped`, the rows running this
    wrapper whose scope holds it, or by one of `proofs`, the rows running the proofs wrapper whose scope holds it.
    A proof driver is a proofs row's to run, so one that none of them lists is named as theirs to add."""
    if scopes.is_driver(path) and not proofs:
        return [scopes.run_by_no_proofs_row(path)]
    runners = [*scoped, *proofs]
    if len(runners) > 1:
        return [scopes.run_by_several(path, runners)]
    if not runners:
        return [f"{path}: no row runs it: move it into the pytests scope or directly into gate/proofs/drivers/"]
    return []


def misplaced(tracked: set[str], runs: set[str]) -> list[str]:
    """Every Python file under gate/, tracked or not, that could hold tests nobody runs or two rows run, and every
    way one of them would be imported in another's place (`rows.collisions`).

    `runs` is this row's own scope: the modules it is about to run. The other rows' scopes come from the registry:
    those of the rows running this wrapper, and those of the rows running the proofs wrapper. If one of them cannot
    be read, its failure line stands for every module it might have held.
    """
    own, row_dir = os.environ["GATE_ROW"], os.environ["GATE_ROW_DIR"]
    scoped, unlisted = scopes.other_scopes(WRAPPER, own, row_dir)
    scoped[own] = runs
    proofs, unread = scopes.other_scopes(scopes.PROOFS_WRAPPER, own, row_dir)
    unlisted += [line for line in unread if line not in unlisted]  # an unreadable registry is one line, not two
    found: list[str] = []
    walked: list[str] = []
    for directory, _, names in os.walk("gate"):
        for name in names:
            path = os.path.join(directory, name)
            if not name.endswith(".py"):
                continue
            walked.append(path)
            if name.endswith("_test.py"):
                found.append(f"{path}: misnamed: test modules are test_*.py")
            elif (
                "tests" in path.split("/")[:-1]
                and not name.startswith("test_")
                and name not in ALLOWED_IN_TESTS
                and not SUPPORT_MODULE.fullmatch(name)
            ):
                found.append(
                    f"{path}: not a test module: "
                    "a tests directory holds test_*.py, __init__.py, support.py and support_<topic>.py"
                )
            elif name.startswith("test_") and path not in tracked:
                found.append(f"{path}: untracked, so it never runs: git add it")
            elif name.startswith("test_") and not unlisted:
                found += wrongly_run(
                    path,
                    [row for row, scope in scoped.items() if path in scope],
                    [row for row, scope in proofs.items() if path in scope],
                )
    return found + unlisted + rows.collisions(walked)


def missing_init(paths: list[str]) -> list[str]:
    """A namespace package imports without __init__.py, but such a directory breaks the layout rule."""
    found: list[str] = []
    for path in paths:
        parents = path.split("/")[:-1]
        for depth in range(1, len(parents) + 1):
            init = os.path.join(*parents[:depth], "__init__.py")
            if not os.path.exists(init):
                found.append(f"{path}: {init} is missing")
                break
    return found


def row_scope(row_dir: str, paths: list[str]) -> set[str]:
    """The row's whole scope as the runner expanded it, not the list handed to this command."""
    return scopes.own_scope(row_dir, paths)


def main(argv: list[str]) -> int:
    row_dir = rows.start()
    paths = [rows.show(path) for path in rows.read_list(argv[1])]
    try:
        tracked = tracked_under_gate(row_dir)
    except OSError as e:  # the walk needs the tracked set: one named line, as every row's fault
        rows.covered(0)
        return rows.finish([str(e)])
    failures = misplaced(tracked, row_scope(row_dir, paths)) + missing_init(paths)
    passed, problems = rows.run_modules(PYTHON, paths, row_dir)
    rows.covered(passed)
    return rows.finish(sorted(set(failures + problems)))  # the walk and run_modules may name one collision


if __name__ == "__main__":
    sys.exit(main(sys.argv))
