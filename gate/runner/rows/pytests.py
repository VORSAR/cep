"""The pytests rows: the gate's tracked test modules, each in its own process under the pinned CPython (design note
§5).

Before running, a row looks for test files that would silently never run: a misnamed module, a stray file under a
tests directory, an untracked module, a module in a directory without __init__.py, and a tracked module that no
row runs (break-it QB1). Each one fails, naming the file. GATE_COVERED counts the modules that passed.

Several registry rows may run this wrapper, each over its own scope, so the modules can run in more than one job.
Every tracked test module under gate/ must be in the scope of exactly one of them, or else directly in
gate/proofs/drivers/, whose modules the proofs row runs. Each row checks that for all of them together: it takes
its own scope as the runner expanded it and reads the other rows' scopes from gate/registry.json, so a row that is
removed or narrowed is red in the rows that remain, and a module that two rows run is red in each of them.

The other rows' scopes are the tracked registry's, whatever registry the run itself was given: a run under another
registry is checked against the tracked one's rows, not its own.
"""

import os
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))))

from gate.runner import registry, rows

PYTHON = "python3.15"
ALLOWED_IN_TESTS = frozenset({"__init__.py", "support.py"})
REGISTRY = "gate/registry.json"
WRAPPER = "gate/runner/rows/pytests.py"  # the command argument that marks a registry row as one running this wrapper


def tracked_under_gate(row_dir: str) -> set[str]:
    out, err = os.path.join(row_dir, "tracked.stdout"), os.path.join(row_dir, "tracked.stderr")
    code = rows.run_tool(["git", "ls-files", "-z", "--", "gate"], out, err)
    if code != 0:
        raise OSError(f"git ls-files: exit {code}: {rows.read_text(err).strip()}")
    return {rows.show(path) for path in rows.read_list(out)}


PROOF_DRIVERS = ("gate", "proofs", "drivers")
PROOFS_ROW = "proofs"


def run_by_proofs_row(path: str) -> bool:
    """The proofs row runs the test modules directly in gate/proofs/drivers/, and nothing deeper."""
    parts = path.split("/")
    return len(parts) == len(PROOF_DRIVERS) + 1 and tuple(parts[:-1]) == PROOF_DRIVERS


def other_rows(own: str) -> tuple[list[registry.Row], list[str]]:
    """The registry's other rows that run this wrapper, and a failure line if the registry cannot be read: without
    it nothing says which modules another row runs."""
    try:
        return [row for row in registry.load(REGISTRY) if WRAPPER in row.command and row.id != own], []
    except registry.RegistryError as e:
        return [], [str(e) if REGISTRY in str(e) else f"{REGISTRY}: {e}"]


def other_scopes(own: str, row_dir: str) -> tuple[dict[str, set[str]], list[str]]:
    """What each other row running this wrapper runs, by row id, and a failure line for each scope that could not
    be listed. A scope is listed as the runner expands a git scope: its pathspecs, whole, to `git ls-files`."""
    others, failures = other_rows(own)
    found: dict[str, set[str]] = {}
    for row in others:
        kind, *pathspecs = row.expected_scope
        if kind != "git":
            failures.append(f"{REGISTRY}: row {row.id}: a row of test modules needs a git expected_scope, not {kind}")
            continue
        out, err = os.path.join(row_dir, f"scope.{row.id}.stdout"), os.path.join(row_dir, f"scope.{row.id}.stderr")
        status = rows.run_tool(["git", "ls-files", "-z", "--", *pathspecs], out, err)
        if status == 0:
            found[row.id] = {rows.show(path) for path in rows.read_list(out)}
        else:
            failures.append(f"{REGISTRY}: row {row.id}: git ls-files: exit {status}: {rows.read_text(err).strip()}")
    return found, failures


def wrongly_run(path: str, scoped: list[str]) -> list[str]:
    """The failure of a tracked test module that is not run exactly once: by one of `scoped`, the rows running this
    wrapper whose scope holds it, or by the proofs row."""
    runners = sorted([*scoped, PROOFS_ROW]) if run_by_proofs_row(path) else scoped
    if len(runners) > 1:
        return [f"{path}: rows {' and '.join(runners)} each run it: leave it in one row's expected_scope"]
    if not runners:
        return [f"{path}: no row runs it: move it into the pytests scope or directly into gate/proofs/drivers/"]
    return []


def misplaced(tracked: set[str], runs: set[str]) -> list[str]:
    """Every Python file under gate/, tracked or not, that could hold tests nobody runs or two rows run, and every
    way one of them would be imported in another's place (QB10, `rows.collisions`).

    `runs` is this row's own scope: the modules it is about to run. The other rows' scopes come from the registry.
    """
    own = os.environ["GATE_ROW"]
    scopes, unlisted = other_scopes(own, os.environ["GATE_ROW_DIR"])
    scopes[own] = runs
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
            elif "tests" in path.split("/")[:-1] and not name.startswith("test_") and name not in ALLOWED_IN_TESTS:
                found.append(
                    f"{path}: not a test module: a tests directory holds test_*.py, __init__.py and support.py"
                )
            elif name.startswith("test_") and path not in tracked:
                found.append(f"{path}: untracked, so it never runs: git add it")
            elif name.startswith("test_"):
                found += wrongly_run(path, sorted(row for row, scope in scopes.items() if path in scope))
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
    """The row's whole scope as the runner expanded it ($GATE_ROW_DIR/files.nul), not the list handed to this
    command: a command narrowed by mistake must still be caught by its count, not mistaken for a stray module."""
    scope = os.path.join(row_dir, "files.nul")
    return {rows.show(path) for path in rows.read_list(scope)} if os.path.exists(scope) else set(paths)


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
