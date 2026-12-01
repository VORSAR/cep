"""Verdict precedence (design note §4): the first match gives the reason, so one run has one story."""

from dataclasses import dataclass, field

from gate.runner.covered import Covered


@dataclass(frozen=True)
class Facts:
    """What happened to one row. No judgement lives here; `decide` is the only place reasons are composed."""

    cap_s: int
    min_wants: int = 0
    parity_failed: bool = False
    skipped: int = -1  # T0: the tracked count of a scope with nothing staged (gate design §12.3); -1: not skipped
    stopped: str = ""  # the reason unfinished rows carry: "interrupted", or the ceiling's reason
    timed_out: bool = False
    spawn_error: str = ""
    scope_error: str = ""
    left_running: bool = False
    left_detail: str = ""  # what the probe saw, when it saw something (S1.1c-1-1)
    returncode: int = 0  # Popen's convention: negative means killed by that signal
    first_failure: str = ""  # the row's own first failure line, if it printed one (step.first_failure)
    covered: Covered = field(default_factory=Covered)
    expected: int = 0


@dataclass(frozen=True)
class Verdict:
    ok: bool
    reason: str
    skip: bool = False


def decide(facts: Facts) -> Verdict:
    if facts.parity_failed:
        return Verdict(False, "not run: parity failed")
    if facts.skipped >= 0:
        return Verdict(True, f"skip: nothing staged in scope ({facts.skipped} tracked)", skip=True)
    if facts.stopped:
        return Verdict(False, facts.stopped)
    if facts.timed_out:
        return Verdict(False, f"timeout after {facts.cap_s}s")
    if facts.spawn_error:
        return Verdict(False, f"could not start: {facts.spawn_error}")
    if facts.scope_error:
        return Verdict(False, f"scope error: {facts.scope_error}")
    if facts.left_running:
        return Verdict(
            False, f"left running processes: {facts.left_detail}" if facts.left_detail else "left running processes"
        )
    if facts.returncode < 0:
        return Verdict(False, f"killed by signal {-facts.returncode}")
    if facts.returncode > 0:
        # owner, 2026-11-03 (review BA3): a red row's reason shows its first failure line, not a bare exit code.
        return Verdict(
            False,
            f"exit {facts.returncode}: {facts.first_failure}" if facts.first_failure else f"exit {facts.returncode}",
        )
    if facts.covered.problem:
        return Verdict(False, facts.covered.problem)
    if facts.covered.count != facts.expected:
        return Verdict(False, f"covered {facts.covered.count} ≠ expected {facts.expected}")
    if facts.covered.count < facts.min_wants:
        return Verdict(False, f"covered {facts.covered.count} < min_wants {facts.min_wants}")
    return Verdict(True, f"covered {facts.covered.count}")
