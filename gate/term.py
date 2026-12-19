"""SIGTERM as an exception, so a stopped process cleans up before it exits.

The runner stops a row with SIGTERM to its process group, then SIGKILL after a grace. TERM's default action ends a
Python process at once: no `finally` and no test cleanup runs, so a child it started in a session of its own (a
nested gate, an in-test runner's rows, a CPU hog) outlives it, parented to init. Every gate program that starts
such children calls `install()` first: the first TERM then raises Terminated in the main thread, wherever it is, and
the program's own `finally` blocks and cleanups run within the grace. A later TERM changes nothing, so a cleanup is
never cut short by a second one. gate/runner/pyshim.py, standalone by design, carries its own copy of this rule.
"""

import concurrent.futures
import contextlib
import os
import signal
import subprocess
import time
from collections.abc import Callable, Iterable, Iterator
from typing import Any


class Terminated(BaseException):
    """Raised once, by the first SIGTERM. A BaseException, so an `except Exception` cannot swallow the stop."""


_STOP = "stopped by SIGTERM"
# The longest wait_for_exit sleeps before a stop that is already pending raises: 2 % of the runner's 5 s grace, so a
# stopped program still passes the TERM on and cleans up inside it; ten wakeups a second cost nothing measurable.
STOP_CHECK_SLICE_S = 0.1
# Inside critical(): a first TERM is held here, raised when the block ends.
_held = {"inside": 0, "pending": False}


def _ignore(signum: int, frame: object) -> None:
    """The first TERM is already being acted on."""


def install(on_term: Callable[[], None] = lambda: None) -> None:
    """From now on the first SIGTERM calls `on_term`, then raises Terminated in the main thread — at once, or, inside
    `critical()`, when the block ends."""

    def handler(signum: int, frame: object) -> None:
        signal.signal(signal.SIGTERM, _ignore)
        on_term()
        if _held["inside"]:
            _held["pending"] = True
            return
        raise Terminated(_STOP)

    signal.signal(signal.SIGTERM, handler)


@contextlib.contextmanager
def critical() -> Iterator[None]:
    """A block a first TERM never interrupts: it is raised when the block ends.

    For starting a child and taking hold of it: `proc = popen(...)` can be stopped after the child exists and before
    `proc` is set, and the caller's cleanup then holds nothing to stop (T4 hit it once under load; 19/20 under the
    stress harness). Inside this block the stop waits until the caller holds the child.
    """
    _held["inside"] += 1
    try:
        yield
    finally:
        _held["inside"] -= 1
        if not _held["inside"] and _held["pending"]:
            _held["pending"] = False
            raise Terminated(_STOP)


def wait_for_exit(
    proc: subprocess.Popen[bytes], timeout_s: float | None = None, *, now_ns: Callable[[], int] = time.monotonic_ns
) -> int:
    """`proc.wait(timeout_s)`, in slices of at most STOP_CHECK_SLICE_S, so a stop is acted on within one slice.

    CPython runs a Python handler only when the main thread next checks for one; the C-level handler only sets a
    flag. A TERM handled just before a blocking call begins (or by another thread) leaves the call asleep with the
    handler pending, and on CPython 3.15 `Popen.wait` is one pidfd poll (Linux) or one kqueue wait (macOS) for the
    whole timeout, a blocking waitpid without one: the stop would wait for the child to end. Between slices the
    pending handler runs and raises Terminated. Past `timeout_s` it raises TimeoutExpired naming `timeout_s`.
    """
    deadline_ns = None if timeout_s is None else now_ns() + round(timeout_s * 1e9)
    while True:
        slice_s = STOP_CHECK_SLICE_S
        if deadline_ns is not None:
            slice_s = min(slice_s, max(deadline_ns - now_ns(), 0) / 1e9)
        try:
            return proc.wait(timeout=slice_s)
        except subprocess.TimeoutExpired:
            if deadline_ns is not None and now_ns() >= deadline_ns:
                raise subprocess.TimeoutExpired(proc.args, timeout_s) from None


def wait_for_futures(futures: Iterable[concurrent.futures.Future[Any]]) -> None:
    """`concurrent.futures.wait(futures)`, in slices of at most STOP_CHECK_SLICE_S, for wait_for_exit's reason: a lock
    wait with no timeout sleeps through a stop handled just before it began, until a future ends."""
    pending = set(futures)
    while pending:
        _, pending = concurrent.futures.wait(pending, timeout=STOP_CHECK_SLICE_S)


def wait_for_any[T](
    futures: Iterable[concurrent.futures.Future[T]], *, wait: Callable[..., Any] = concurrent.futures.wait
) -> set[concurrent.futures.Future[T]]:
    """The futures that are done, once at least one is: `concurrent.futures.wait` for the first to complete, in slices
    of at most STOP_CHECK_SLICE_S, for wait_for_futures' reason."""
    pending = set(futures)
    while True:
        done, _ = wait(pending, timeout=STOP_CHECK_SLICE_S, return_when=concurrent.futures.FIRST_COMPLETED)
        if done:
            return done


def popen(argv: list[str], **kwargs: Any) -> subprocess.Popen[bytes]:
    """subprocess.Popen in a session of its own, whose child is never lost to a TERM.

    The first TERM raises wherever the program is, and that can be inside Popen's own start-up after the fork,
    before Popen returns: the caller then never holds the child, and nothing stops it (a race seen under load). So
    the start-up runs here, and if it is interrupted the child's group is killed and reaped before the exception
    goes on.
    """
    proc = subprocess.Popen.__new__(subprocess.Popen)
    try:
        proc.__init__(argv, start_new_session=True, **kwargs)
    except BaseException:
        if getattr(proc, "pid", None):
            with contextlib.suppress(ProcessLookupError, PermissionError):
                os.killpg(proc.pid, signal.SIGKILL)
            with contextlib.suppress(Exception):
                proc.wait()
        raise
    return proc
