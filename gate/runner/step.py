"""One step, run in a worker thread: scope, files.nul, the row's own process.

A step only gathers facts. The scheduler owns time and signals; `verdict.decide` owns the judgement.
"""

import hashlib
import os
from collections.abc import Mapping
from dataclasses import dataclass, field

from gate.runner import covered, env, records, scope
from gate.runner.covered import Covered
from gate.runner.proc import Group
from gate.runner.registry import FILES_TOKEN, Row

FILES_NAME = "files.nul"


@dataclass(frozen=True)
class Context:
    repo: str
    run_dir: str
    tier: str
    clean_env: Mapping[str, str]
    share: int  # the CPUs of a row that may run beside others
    cpus: int  # the run's CPUs, all of them for an exclusive row, which runs alone


@dataclass(frozen=True)
class Outcome:
    scope_error: str = ""
    spawn_error: str = ""
    returncode: int | None = None  # None: no process of the row's own ever ran
    left_running: bool = False
    left_detail: str = ""  # what the probe saw
    covered: Covered = field(default_factory=Covered)
    expected: int = 0
    scope_sha256: str = ""
    first_failure: str = ""
    skipped: int = -1  # T0 only: the tracked count of a scope with nothing staged; -1 when not skipped
    tracked: int = -1  # T0 only: the tracked count of a scope cut to its staged files; -1 when not cut


def first_failure(stdout: bytes) -> str:
    """The row's own explanation of a red exit, for its reason.

    The first stdout line that starts `failed: ` (the wrappers' `rows.finish`) or `FAIL ` (the coverage instrument),
    without that marker, or one that starts `internal error: ` (a row's crash), whole. "" if there is none.
    """
    for line in stdout.decode("utf-8", errors="replace").splitlines():
        for marker, keep in (("failed: ", False), ("FAIL ", False), ("internal error: ", True)):
            if line.startswith(marker):
                return line if keep else line.removeprefix(marker)
    return ""


def row_dir(run_dir: str, row: Row) -> str:
    """A row's private directory. A row it needs is therefore its sibling."""
    return os.path.join(run_dir, "rows", row.job, row.id)


def execute(row: Row, group: Group, ctx: Context) -> Outcome:
    directory = row_dir(ctx.run_dir, row)
    os.makedirs(directory)
    cpus = ctx.cpus if row.exclusive else ctx.share
    row_env = env.row_env(ctx.clean_env, tier=ctx.tier, row=row.id, run_dir=ctx.run_dir, row_dir=directory, cpus=cpus)
    try:
        expansion = scope.expand(
            row.expected_scope, group=group, cwd=ctx.repo, env=row_env, row_dir=directory, staged=ctx.tier == "T0"
        )
    except scope.NothingStaged as e:
        return Outcome(skipped=e.tracked)
    except scope.ScopeError as e:
        return Outcome(scope_error=str(e))
    except scope.Stopped:
        return Outcome()

    files = os.path.join(directory, FILES_NAME)
    listing = b"".join(item + b"\0" for item in expansion.items)
    records.write_atomic(files, listing)
    digest = hashlib.sha256(listing).hexdigest()
    not_spawned = Outcome(expected=expansion.count, scope_sha256=digest)

    stdout = os.path.join(directory, "stdout")
    argv = [files if arg == FILES_TOKEN else arg for arg in row.command]
    try:
        proc = group.spawn(argv, cwd=ctx.repo, env=row_env, stdout=stdout, stderr=os.path.join(directory, "stderr"))
    except OSError as e:
        return Outcome(spawn_error=str(e), expected=expansion.count, scope_sha256=digest)
    if proc is None:
        return not_spawned
    returncode, left_running = group.reap(proc)
    if left_running:  # the whole listing, unbounded; the reason carries it bounded
        records.write_atomic(os.path.join(directory, "left_running.txt"), (group.left_detail + "\n").encode("utf-8"))
    with open(stdout, "rb") as f:
        printed = f.read()
    return Outcome(
        returncode=returncode,
        left_running=left_running,
        left_detail=group.left_detail,
        covered=covered.parse(printed),
        expected=expansion.count,
        scope_sha256=digest,
        first_failure=first_failure(printed),
        tracked=expansion.tracked,
    )
