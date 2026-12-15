"""A go test run under CPU hogs, and its per-test pass counts.

    python3.15 -I -B gate/bench/load.py [--hogs <n>] [--coverprofile <file>] [--wall <seconds>] -- <go test args>
    python3.15 -I -B gate/bench/load.py [--hogs <n>] [--wall <seconds>] --timing <path>

Starts the hogs (default gate/runner/stress.py's hog_count()), runs `go test -json [-coverprofile=<file>] <args>`
through gorun with a wall-clock limit (default 3600 s), and stops the hogs whatever happened, a SIGTERM included.
For each top-level test it prints `<Test>: k/N under load (hogs <n>)`, k its pass actions and N its pass and fail
actions and its runs that never ended (a run action with no result: the test binary died under the test, a -timeout
panic or a crash), each of those a failed run. Before the verdict of a red run, or of one where no test ran, come
the `panic:` and FAIL lines of go test's output events (under -json the binary's output, a panic's included, is on
stdout), then the tail of go test's stderr. Exit 0 when every test is N/N with N >= 1 and go test exited 0; 1 when
a test failed or go test exited non-zero; 2 when no test ran, the wall clock killed the run, or an internal error,
a hog that died early included: the counts and those lines are printed all the same. The last line says which.

With --timing (instead of `-- <go test args>`, and without --coverprofile) it loads the
timing list (gate/runner/timing.py; a refused list is exit 2, `error: timing.json: ...`, before any hog starts) and,
under one hog set, runs each go entry in file order as `go test -json -count=<count> -run ^<test>$ -timeout <t>s
./<pkg>`, t = min(timeout_s, time left of --wall less 60 s) (at least 1) and its wall clock min(time left, timeout_s +
120 s), so go's own -timeout panic comes first and the wall clock is the backstop: one hung entry spends its own cap,
not the night's wall. It prints `<pkg> <test>: k/N under load (hogs <n>)`, then `<pkg> <test>: wall <w> s`, the
entry's measured wall. One `failed:` line per red entry, the first case deciding: killed by the wall clock (the later
entries still run while --wall has time left; once --wall runs out, each is `not run: the wall clock ran out`),
selects no test (N = 0), ran fewer than its count, k < N, go test exit non-zero. Then GATE_COVERED 1 when at least
one entry ran (N >= 1), else 0: the one timing list judged, since
verdict.py wants covered equal to the expected scope's one file (gate/timing.json, as lawdelta's gate/law.json),
and an empty go list judges nothing, a vacuous pass. Exit 1 when an entry failed, else 0.
"""

import argparse
import collections
import json
import os
import signal
import sys
import time
from collections.abc import Iterator, Sequence
from typing import NoReturn

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))

from gate import term
from gate.bench import gorun
from gate.runner import rows, stress, timing

WALL_S = 3600.0
TAIL = 20
PANIC_MARGIN_S = 60
CLOCK = time.monotonic  # tests may replace it


class Error(Exception):
    """Exit 2: the run cannot be judged."""


class Helped(Exception):
    """--help printed the usage: exit 0."""


class _Parser(argparse.ArgumentParser):
    def error(self, message: str) -> NoReturn:
        raise Error(f"usage: {message}")

    def exit(self, status: int = 0, message: str | None = None) -> NoReturn:
        """Reached only from --help, after the usage is printed (error is overridden above)."""
        raise Helped


def _events(text: str) -> Iterator[dict[str, object]]:
    """The JSON objects of go test -json output, in order; lines that are not events are skipped."""
    for line in text.splitlines():
        try:
            record = json.loads(line)
        except json.JSONDecodeError:
            continue
        if isinstance(record, dict):
            yield record


def pass_fail_counts(text: str) -> dict[str, tuple[int, int]]:
    """Per top-level test (a Test with no `/`): its pass actions, and its fail actions plus its runs that never ended.

    A run that never ended is a run action with no pass, fail or skip for it: the binary died while the test ran
    (go test's -timeout panic, a crash), and test2json then fails the package only.
    """
    runs: collections.Counter[str] = collections.Counter()
    ends: collections.Counter[str] = collections.Counter()
    passes: collections.Counter[str] = collections.Counter()
    fails: collections.Counter[str] = collections.Counter()
    seen: set[str] = set()
    for record in _events(text):
        test, action = record.get("Test"), record.get("Action")
        if not isinstance(test, str) or "/" in test or action not in ("run", "pass", "fail", "skip"):
            continue
        seen.add(test)
        runs[test] += action == "run"
        ends[test] += action != "run"
        passes[test] += action == "pass"
        fails[test] += action == "fail"
    return {test: (passes[test], fails[test] + max(runs[test] - ends[test], 0)) for test in sorted(seen)}


def failure_lines(text: str) -> list[str]:
    """The `panic:` and FAIL lines (`FAIL`, `--- FAIL`) of go test -json's output events, in order: where a red run
    says why, since under -json the binary's own output, a panic's included, is on stdout.
    """
    lines = []
    for record in _events(text):
        output = record.get("Output")
        if record.get("Action") == "output" and isinstance(output, str):
            lines += output.splitlines()
    return [line for line in lines if line.startswith(("panic:", "FAIL")) or line.lstrip().startswith("--- FAIL")]


def _output_tail(result: gorun.Result) -> list[str]:
    return [f"  {line}" for line in [*failure_lines(result.stdout)[-TAIL:], *result.stderr.splitlines()[-TAIL:]]]


def _parse_args(argv: Sequence[str]) -> argparse.Namespace:
    parser = _Parser(prog="gate/bench/load.py")
    parser.add_argument("--hogs", type=int)
    parser.add_argument("--coverprofile")
    parser.add_argument("--wall", type=float, default=WALL_S)
    parser.add_argument("--timing")
    parser.add_argument("go_args", nargs=argparse.REMAINDER)
    args = parser.parse_args(argv)
    if args.go_args[:1] == ["--"]:
        args.go_args = args.go_args[1:]
    if args.timing is not None and args.go_args:
        raise Error("usage: --timing and -- <go test args> are exclusive")
    if args.timing is not None and args.coverprofile:
        raise Error("usage: --coverprofile does not apply to --timing")
    if args.timing is None and not args.go_args:
        raise Error("usage: give --timing <path> or -- <go test args>")
    if args.hogs is not None and args.hogs < 0:
        raise Error("--hogs must not be negative")
    if args.wall <= 0:
        raise Error("--wall must be positive")
    return args


def _print(lines: Sequence[str]) -> None:
    for line in lines:
        print(line)
    sys.stdout.flush()


def load(args: argparse.Namespace) -> tuple[int, list[str]]:
    count = stress.hog_count() if args.hogs is None else args.hogs
    argv = ["go", "test", "-json"]
    if args.coverprofile:
        argv.append(f"-coverprofile={args.coverprofile}")
    argv += args.go_args
    with stress.hogs(count, sys.executable) as procs:
        _print([f"hogs: {count}, pids {' '.join(str(p) for p in sorted(p.pid for p in procs))}"])
        result = gorun.run(argv, cwd=os.getcwd(), timeout_s=args.wall)
        counts = pass_fail_counts(result.stdout)
        lines = [f"{test}: {k}/{k + f} under load (hogs {count})" for test, (k, f) in counts.items()]
        if args.coverprofile:
            lines.append(f"coverprofile: {args.coverprofile}")
        below = sorted(test for test, (k, f) in counts.items() if f or not k)
        any_ran = any(k + f for k, f in counts.values())
        if not result.timed_out and (below or not any_ran or result.exit != 0):
            lines += _output_tail(result)
        _print(lines)  # before the block ends: a hog that died early is raised there, in the verdict's place
    if result.timed_out:
        return 2, [f"error: go test killed by the wall clock after {args.wall:g}s"]
    if not any_ran:
        return 2, [f"error: no test ran (go test exit {result.exit})"]
    if below or result.exit != 0:
        return 1, [f"verdict: below N/N: {', '.join(below) or 'none'}; go test exit {result.exit}"]
    return 0, [f"verdict: every test N/N under load ({len(counts)} tests)"]


def _entry(entry: timing.GoTest, left: float, count: int) -> tuple[int, list[str], str | None, bool]:
    """One go entry run with `left` seconds of --wall: whether it ran a test, its lines, its failure, and whether
    --wall ran out under it (its wall clock was the time left, not its own cap)."""
    name = f"{entry.pkg} {entry.test}"
    go_timeout = max(1, int(min(entry.timeout_s, left - PANIC_MARGIN_S)))
    wall = min(left, entry.timeout_s + PANIC_MARGIN_S + 60)
    argv = ["go", "test", "-json", f"-count={entry.count}", "-run", f"^{entry.test}$",
            "-timeout", f"{go_timeout}s", f"./{entry.pkg}"]  # fmt: skip  # argv grouped by flag
    start = CLOCK()
    result = gorun.run(argv, cwd=os.getcwd(), timeout_s=wall)
    took = CLOCK() - start
    k, f = pass_fail_counts(result.stdout).get(entry.test, (0, 0))
    n = k + f
    lines = [f"{name}: {k}/{n} under load (hogs {count})", f"{name}: wall {took:.1f} s"]
    if result.timed_out:
        return int(n >= 1), lines, f"{name}: killed by the wall clock after {wall:g} s", wall >= left
    if n == 0:
        failure = f"{name}: selects no test"
    elif n < entry.count:
        failure = f"{name}: ran {n} times, fewer than its count {entry.count}"
    elif k < n:
        failure = f"{name}: {k}/{n} under load"
    elif result.exit != 0:
        failure = f"{name}: go test exit {result.exit}"
    else:
        return 1, lines, None, False
    return int(n >= 1), [*lines, *_output_tail(result)], failure, False


def load_timing(args: argparse.Namespace) -> int:
    """--timing: each listed go test under one hog set; exit 0 or 1 by rows.finish."""
    entries = timing.load(args.timing).go
    count = stress.hog_count() if args.hogs is None else args.hogs
    deadline = CLOCK() + args.wall
    covered, failures, out_of_time = 0, [], False
    with stress.hogs(count, sys.executable) as procs:
        _print([f"hogs: {count}, pids {' '.join(str(p) for p in sorted(p.pid for p in procs))}"])
        for entry in entries:
            left = deadline - CLOCK()
            if out_of_time or left <= 0:
                out_of_time = True
                failures.append(f"{entry.pkg} {entry.test}: not run: the wall clock ran out")
                continue
            ran, lines, failure, out_of_time = _entry(entry, left, count)
            covered += ran
            _print(lines)
            if failure is not None:
                failures.append(failure)
    rows.covered(1 if covered else 0)  # the one list file judged; see the module docstring
    return rows.finish(failures)


def main(argv: Sequence[str]) -> int:
    signal.signal(signal.SIGCHLD, signal.SIG_DFL)
    term.install()
    try:
        args = _parse_args(argv)
        if args.timing is not None:
            return load_timing(args)
        code, lines = load(args)
    except Helped:
        return 0
    except (Error, timing.LoadError) as e:
        code, lines = 2, [f"error: {e}"]
    except BaseException as e:  # every other failure, a stop included, is exit 2 with its reason
        print(f"error: internal error: {type(e).__name__}: {e}", flush=True)
        raise SystemExit(2) from e
    _print(lines)
    return code


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
