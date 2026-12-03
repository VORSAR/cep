"""The scopes of the registry rows that share one wrapper, so that each of them can check all of them together.

Several registry rows may run one wrapper over test modules, each over its own scope and in a job of its own: the
pytests wrapper over the gate's test modules, the proofs wrapper over the proof drivers. A row takes its own scope
as the runner expanded it and reads the other rows' scopes here, so a module that no row runs, or that two rows run,
is red in every row that remains.

The other rows are the tracked registry's, whatever registry the run itself was given: a run under another registry
is checked against the tracked one's rows, not its own. A registry that cannot be read, a scope that is not a git
scope and a `git ls-files` that fails are each a failure line: without the other rows' scopes nothing is known, so
those lines are then the whole answer, and no module is named as one that no row runs.
"""

import os

from gate.runner import registry, rows

REGISTRY = "gate/registry.json"
PROOFS_WRAPPER = "gate/proofs/row.py"  # the command argument that marks a registry row as one running proof drivers
PROOF_DRIVERS = ("gate", "proofs", "drivers")
TRACKED_DRIVERS = ":(glob)gate/proofs/drivers/test_*.py"  # as a pathspec: `*` never crosses a `/`


def is_driver(path: str) -> bool:
    """A proof driver is a test module directly in gate/proofs/drivers/, and nothing deeper."""
    parts = path.split("/")
    return len(parts) == len(PROOF_DRIVERS) + 1 and tuple(parts[:-1]) == PROOF_DRIVERS


def other_rows(wrapper: str, own: str) -> tuple[list[registry.Row], list[str]]:
    """The registry's other rows whose command names `wrapper`, and a failure line if the registry cannot be read:
    without it nothing says which modules another row runs."""
    try:
        return [row for row in registry.load(REGISTRY) if wrapper in row.command and row.id != own], []
    except registry.RegistryError as e:
        return [], [str(e) if REGISTRY in str(e) else f"{REGISTRY}: {e}"]


def other_scopes(wrapper: str, own: str, row_dir: str) -> tuple[dict[str, set[str]], list[str]]:
    """What each other row running `wrapper` runs, by row id, and a failure line for each scope that could not be
    listed. A scope is listed as the runner expands a git scope: its pathspecs, whole, to `git ls-files`."""
    others, failures = other_rows(wrapper, own)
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


def own_scope(row_dir: str, paths: list[str]) -> set[str]:
    """The row's whole scope as the runner expanded it ($GATE_ROW_DIR/files.nul), not the list handed to its
    command: a command narrowed by mistake must still be caught by its count, not mistaken for a stray module."""
    scope = os.path.join(row_dir, "files.nul")
    return {rows.show(path) for path in rows.read_list(scope)} if os.path.exists(scope) else set(paths)


def run_by_several(path: str, runners: list[str]) -> str:
    """The failure line of a module in the scope of each of `runners`."""
    return f"{path}: rows {' and '.join(sorted(runners))} each run it: leave it in one row's expected_scope"


def run_by_no_proofs_row(path: str) -> str:
    """The failure line of a proof driver that no row running the proofs wrapper has in its scope."""
    return f"{path}: no proofs row runs it: add it to one proofs row's expected_scope"


def unassigned_drivers(own: str, runs: set[str], row_dir: str) -> list[str]:
    """One failure line for each tracked proof driver that is not in the scope of exactly one row running the
    proofs wrapper; or, when a scope or the tracked drivers could not be read, a line for each thing that kept the
    check from knowing, and no driver's: a driver named then as one that no row runs would be a guess, and would
    stand before the real fault in the row's sorted lines.

    `own` is the proofs row asking and `runs` its own scope; the other proofs rows' scopes come from the registry.
    """
    scopes, failures = other_scopes(PROOFS_WRAPPER, own, row_dir)
    scopes[own] = runs
    out, err = os.path.join(row_dir, "drivers.stdout"), os.path.join(row_dir, "drivers.stderr")
    status = rows.run_tool(["git", "ls-files", "-z", "--", TRACKED_DRIVERS], out, err)
    if status != 0:
        failures.append(f"git ls-files: exit {status}: {rows.read_text(err).strip()}")
    if failures:
        return failures
    found: list[str] = []
    for path in sorted(rows.show(tracked) for tracked in rows.read_list(out)):
        runners = [row for row, scope in scopes.items() if path in scope]
        if len(runners) > 1:
            found.append(run_by_several(path, runners))
        elif not runners:
            found.append(run_by_no_proofs_row(path))
    return found
