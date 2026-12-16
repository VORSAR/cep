"""Whether a Go test's result depends on another test of its package, found by running: the test-order row's runner, and
gate/bench/testlist.py's.

A test that needs an earlier test (a package variable it wrote, an environment variable it set, a library it
started) passes in its package's usual order and changes its result when it, or the other one, moves. So each
package's test binary is built once, as `go test` builds it, and every Test, Example and Fuzz function it lists runs in
a process of its own, where no other test ran first; then the whole package runs once for each seed of SEEDS, in the
order `-test.shuffle=<seed>` gives. The seeds are fixed, so a red run repeats. (go shuffles the Test functions; the
fuzz targets' seeds and the examples run after them in their own order.)

Benchmarks are left out: `go test` runs none unless it is asked to, so no result of the suite is theirs, and one run
of each says nothing about its time.

Every run needs its witness, never the exit code alone: a test has passed when the binary exits 0 and printed that
test's own PASS line. A test that fails, skips, times out or never ran is a finding, a skipped subtest too (the unit
row's rule: a skip is never green). The first run of a package that has to be stopped ends that package: its other
runs would each wait out the same limit, so they are left out and the package is not complete. A package that go does
not build, or whose tests cannot be listed, is a finding. A package with no test is complete, with nothing to run;
one whose test files hold tests that its binary does not list is a finding.

Runs of one package go side by side in its directory, as no `go test` runs them: a test that writes to a fixed path
fails here. Each run has a session of its own, and what is left of its process group is killed when the run ends, when
its time is up and when this process is stopped, so nothing a test starts in its group outlives the run.
"""

import concurrent.futures
import contextlib
import dataclasses
import os
import re
import shutil
import signal
import subprocess
import threading
from collections.abc import Callable, Iterable, Mapping, Sequence

from gate import term
from gate.runner import jsonstream, proc

SEEDS = (1, 2, 3, 4, 5)
BUILD_TIMEOUT_S = 900  # one package's test binary, its dependencies not yet compiled
LIST_TIMEOUT_S = 120
QUIT_GRACE_S = 5  # for a stopped Go binary to print its goroutines
STOP_GRACE_S = 2  # when this process is stopped: inside the gate runner's own 5 s grace
TAIL_LINES = 30  # shown of each of a failed run's two outputs

_LISTED = re.compile(r"(Test|Example|Fuzz|Benchmark)\w*")
# A test in a test file's source; an example is left out, as go lists none that has no output to compare.
_DECLARED = re.compile(r"^func (?!TestMain\()(?:Test|Fuzz|Benchmark)(?![a-z])\w*\(", re.M)
# The end of a test or subtest under -test.v=test2json, which marks go's own lines with ^V: no text a test prints
# reads as one.
_END = re.compile(r"\x16--- (PASS|FAIL|SKIP): (\S+) \(")
_MARKS = re.compile(r"[\x0e\x0f\x16]")  # ^N and ^O stand around an error's text, ^V before go's own lines
_CRASH = re.compile(r"^(?:panic: |fatal error: |SIGQUIT: )", re.M)
_TIMED_OUT = re.compile(r"^panic: (test timed out after \S+)", re.M)


@dataclasses.dataclass(frozen=True)
class Limits:
    """In seconds: the -test.timeout of one test's run and of a whole package's, and how long past it a binary that
    did not stop by itself is stopped from outside."""

    alone_s: int = 300
    shuffled_s: int = 1200  # twice go test's default: several whole packages run side by side on the same CPUs
    margin_s: int = 60  # the margin cmd/go gives a test binary


LIMITS = Limits()


class ListFailed(Exception):
    """go could not say which packages a module has."""


class _Stopped(Exception):
    """The check is being stopped: no run starts."""


@dataclasses.dataclass(frozen=True)
class Package:
    path: str  # its import path
    directory: str  # absolute
    module: str  # its module's directory, relative to the tree's root
    pattern: str  # its directory as a go command in the module names it, ./internal/event
    test_files: tuple[str, ...]  # their names in the directory


@dataclasses.dataclass(frozen=True)
class Finding:
    """One thing wrong: a line naming the package, the test or the seed, and what happened; the command that repeats
    it in the tree's root; the end of the failing output."""

    package: str  # its import path
    what: str
    repeat: str
    tail: tuple[str, ...]

    def details(self) -> list[str]:
        return [self.what, f"    repeat: {self.repeat}", *(f"    | {line}" for line in self.tail)]


@dataclasses.dataclass(frozen=True)
class Report:
    findings: tuple[Finding, ...]  # by package, then the tests alone, then the seeds
    alone: int  # the tests that ran alone
    complete: frozenset[str]  # the import paths of the packages whose every run took place


@dataclasses.dataclass(frozen=True)
class Ended:
    """One finished run; killed says its time was up and it was stopped from outside."""

    code: int
    killed: bool
    out: str
    err: str

    def ends(self) -> dict[str, str]:
        """PASS, FAIL or SKIP of each test and subtest that came to its end."""
        return {m[2]: m[1] for m in _END.finditer(self.out)}

    def timed_out(self) -> str:
        """Why the run counts as hung, or ""."""
        if self.killed:
            return "stopped from outside, past its -test.timeout"
        m = _TIMED_OUT.search(self.err)
        return m[1] if m and self.code != 0 else ""

    def tail(self) -> tuple[str, ...]:
        """The end of each output; of one that holds a crash, its start: go says there what happened and where, and
        every other goroutine and the registers after it."""
        shown: list[str] = []
        for text in (_MARKS.sub("", self.out), self.err):
            crash = _CRASH.search(text)
            shown += text[crash.start() :].splitlines()[:TAIL_LINES] if crash else text.splitlines()[-TAIL_LINES:]
        return tuple(shown)


class Runs:
    """Child processes, at most at_once at a time, each with its output in files under out_dir."""

    def __init__(self, at_once: int, env: Mapping[str, str], out_dir: str) -> None:
        self._at_once = at_once
        self._env = dict(env)
        self._out_dir = out_dir
        self._lock = threading.Lock()
        self._live: dict[int, proc.Group] = {}  # by run number
        self._started = 0
        self._stopped = False

    def run(self, argv: Sequence[str], cwd: str, timeout_s: float) -> Ended:
        """Run argv to its end in a session of its own; nothing of its group is left when this returns. Past
        timeout_s the group gets a QUIT, at which a Go binary prints where each goroutine waits, then a KILL."""
        group = proc.Group()
        with self._lock:
            if self._stopped:
                raise _Stopped
            self._started += 1
            number = self._started
            self._live[number] = group
        out, err = (os.path.join(self._out_dir, f"run{number}.{stream}") for stream in ("stdout", "stderr"))
        try:
            child = group.spawn(argv, cwd=cwd, env={**self._env, "PWD": cwd}, stdout=out, stderr=err)
            if child is None:
                raise _Stopped
            killed = False
            try:
                child.wait(timeout_s)
            except subprocess.TimeoutExpired:
                killed = True
                group.signal(signal.SIGQUIT)
                with contextlib.suppress(subprocess.TimeoutExpired):
                    child.wait(QUIT_GRACE_S)
                group.signal(signal.SIGKILL)
            code, _ = group.reap(child)
            return Ended(code, killed, _read(out), _read(err))
        finally:
            with self._lock:
                del self._live[number]
            for path in (out, err):
                with contextlib.suppress(FileNotFoundError):
                    os.remove(path)

    def map[T, R](self, work: Callable[[T], R], items: Iterable[T]) -> list[R]:
        """work(item) for each item in threads, in the items' order. The runs go on in threads, so a SIGTERM, which
        raises in the main thread, never loses a child between its start and its group being held."""
        pool = concurrent.futures.ThreadPoolExecutor(max_workers=self._at_once)
        futures: list[concurrent.futures.Future[R]] = []
        try:
            futures += [pool.submit(work, item) for item in items]
            term.wait_for_futures(futures)
            return [future.result() for future in futures]
        except BaseException:
            self._stop(futures)
            raise
        finally:
            pool.shutdown(wait=True, cancel_futures=True)

    def _stop(self, futures: Sequence[concurrent.futures.Future]) -> None:
        """TERM to every live group, a grace, then KILL; a run not yet started never is."""
        with self._lock:
            self._stopped = True
            live = list(self._live.values())
        try:
            for group in live:
                group.signal(signal.SIGTERM)
            concurrent.futures.wait(futures, timeout=STOP_GRACE_S)
        finally:
            for group in live:
                group.signal(signal.SIGKILL)


def _read(path: str) -> str:
    with open(path, "rb") as f:
        return f.read().decode("utf-8", errors="replace")


def list_packages(
    root: str, module: str, patterns: Sequence[str], env: Mapping[str, str], out_dir: str
) -> list[Package]:
    """The packages of one module of the tree at root that patterns match, sorted; a package go cannot load, and
    patterns that match nothing, are a ListFailed."""
    where = os.path.join(root, module) if module != "." else root
    argv = ["go", "list", "-json=ImportPath,Dir,TestGoFiles,XTestGoFiles", *patterns]
    runs = Runs(1, env, out_dir)
    [ended] = runs.map(lambda command: runs.run(command, where, LIST_TIMEOUT_S), [argv])
    what = f"go list {' '.join(patterns)} in {module}"
    if ended.code != 0 or ended.killed:
        raise ListFailed(f"{what}: exit {ended.code}: {' '.join(ended.err.split())}")
    found = []
    for entry in jsonstream.parse(ended.out.encode("utf-8")):
        directory = os.path.relpath(os.path.realpath(entry["Dir"]), os.path.realpath(where))
        pattern = "." if directory == "." else f"./{directory}"
        test_files = (*entry.get("TestGoFiles", ()), *entry.get("XTestGoFiles", ()))
        found.append(Package(entry["ImportPath"], entry["Dir"], module, pattern, test_files))
    if not found:
        raise ListFailed(f"{what}: no package")
    return sorted(found, key=lambda p: p.path)


def _repeat(package: Package, *flags: str) -> str:
    """The go test command, run in the tree's root, that makes one of the package's runs again."""
    module = "" if package.module == "." else f"-C {package.module} "
    return f"CGO_ENABLED=0 go {module}test -count=1 -v {' '.join(flags)} {package.pattern}"


def alone_problem(name: str, ended: Ended) -> str:
    """What is wrong with name's run on its own, as the rest of a sentence about it; "" when it passed."""
    if hung := ended.timed_out():
        return f"hangs when it runs alone: {hung}"
    if ended.code != 0:
        return f"fails when it runs alone: exit {ended.code}"
    ends = ended.ends()
    if skipped := sorted(n for n, end in ends.items() if end == "SKIP"):
        under = "" if skipped == [name] else f" ({', '.join(skipped)})"
        return f"skips when it runs alone{under}"
    if ends.get(name) != "PASS":
        return "did not run to its end alone, though its binary exited 0"
    return ""


def shuffled_problem(seed: int, names: Sequence[str], ended: Ended, skip_alone: Iterable[str] = ()) -> str:
    """What is wrong with a run of the whole package in seed's order; "" when every test passed. A test that skips
    alone is named by that run, not here."""
    order = f"shuffled with seed {seed}"
    if hung := ended.timed_out():
        return f"hangs {order}: {hung}"
    ends = ended.ends()
    if ended.code != 0:
        failed = [n for n in names if ends.get(n) == "FAIL"]
        return f"fails {order}: {', '.join(failed) or 'no test is named'}: exit {ended.code}"
    if skipped := sorted(n for n, end in ends.items() if end == "SKIP" and n.partition("/")[0] not in skip_alone):
        return f"skips {', '.join(skipped)} {order}"
    if missing := [n for n in names if n not in ends]:
        return f"never ran {', '.join(missing)} to its end {order}, though its binary exited 0"
    return ""


class _Check:
    """One package's binary, its tests, and what its runs showed."""

    def __init__(self, package: Package, binary: str, limits: Limits) -> None:
        self.package = package
        self.binary = binary
        self.limits = limits
        self.names: list[str] = []
        self.broken: Finding | None = None  # not built, or its tests not listed
        self.hung = threading.Event()
        self.alone: dict[str, Ended] = {}
        self.shuffled: dict[int, Ended] = {}

    def build(self, runs: Runs, root: str) -> None:
        package = self.package
        where = os.path.join(root, package.module) if package.module != "." else root
        built = runs.run(["go", "test", "-c", "-o", self.binary, package.pattern], where, BUILD_TIMEOUT_S)
        if built.code != 0 or built.killed or not os.path.exists(self.binary):
            what = f"{package.path}: its test binary does not build: exit {built.code}"
            self.broken = Finding(package.path, what, _repeat(package, "-run", "'^$'"), built.tail())
            return
        listed = runs.run([self.binary, "-test.list=.*"], package.directory, LIST_TIMEOUT_S)
        if listed.code != 0 or listed.killed:
            what = f"{package.path}: its tests cannot be listed: exit {listed.code}"
            self.broken = Finding(package.path, what, _repeat(package, "-list", "'.*'"), listed.tail())
            return
        found = [m for line in listed.out.splitlines() if (m := _LISTED.fullmatch(line))]
        self.names = [m[0] for m in found if m[1] != "Benchmark"]
        sources = (_read(os.path.join(package.directory, name)) for name in package.test_files)
        if not found and any(_DECLARED.search(source) for source in sources):
            # A TestMain that never calls m.Run: go test says ok and runs nothing.
            what = f"{package.path}: its test files hold tests, and its test binary lists none"
            self.broken = Finding(package.path, what, _repeat(package, "-list", "'.*'"), listed.tail())

    def _run(self, runs: Runs, timeout_s: int, flag: str) -> Ended | None:
        """One run of the binary as `go test -json` makes it; None once a run of this package hung."""
        if self.hung.is_set():
            return None
        argv = [self.binary, "-test.v=test2json", "-test.paniconexit0", "-test.count=1", f"-test.timeout={timeout_s}s"]
        ended = runs.run([*argv, flag], self.package.directory, timeout_s + self.limits.margin_s)
        if ended.timed_out():
            self.hung.set()
        return ended

    def run_alone(self, runs: Runs, name: str) -> None:
        ended = self._run(runs, self.limits.alone_s, f"-test.run=^{name}$")
        if ended is not None:
            self.alone[name] = ended

    def run_shuffled(self, runs: Runs, seed: int) -> None:
        ended = self._run(runs, self.limits.shuffled_s, f"-test.shuffle={seed}")
        if ended is not None:
            self.shuffled[seed] = ended

    def findings(self) -> list[Finding]:
        if self.broken is not None:
            return [self.broken]
        path = self.package.path
        found = []
        skip_alone = set()
        in_suite = {n for ended in self.shuffled.values() for n, end in ended.ends().items() if end == "PASS"}
        for name in (n for n in self.names if n in self.alone):
            ended = self.alone[name]
            if problem := alone_problem(name, ended):
                if problem.startswith("skips"):
                    skip_alone.add(name)
                    problem += ", and runs in the suite" if name in in_suite else ""
                repeat = _repeat(self.package, "-run", f"'^{name}$'")
                found.append(Finding(path, f"{path}: {name} {problem}", repeat, ended.tail()))
        for seed, ended in sorted(self.shuffled.items()):
            if problem := shuffled_problem(seed, self.names, ended, skip_alone):
                repeat = _repeat(self.package, f"-shuffle={seed}")
                found.append(Finding(path, f"{path}: {problem}", repeat, ended.tail()))
        return found

    def complete(self) -> bool:
        return self.broken is None and not self.hung.is_set()


def check(
    packages: Sequence[Package],
    *,
    root: str,
    env: Mapping[str, str],
    out_dir: str,
    at_once: int,
    limits: Limits = LIMITS,
) -> Report:
    """Build each package's test binary, run each of its tests alone and the package once per seed, at most at_once
    processes at a time. The binaries are under out_dir while this runs."""
    runs = Runs(at_once, env, out_dir)
    binaries = os.path.join(out_dir, "bin")
    os.mkdir(binaries)
    try:
        tested = [p for p in packages if p.test_files]
        checks = [_Check(p, os.path.join(binaries, f"{i}.test"), limits) for i, p in enumerate(tested)]
        runs.map(lambda c: c.build(runs, root), checks)
        runs.map(lambda item: item[0].run_alone(runs, item[1]), [(c, name) for c in checks for name in c.names])
        testing = [c for c in checks if c.names]
        runs.map(lambda item: item[0].run_shuffled(runs, item[1]), [(c, seed) for c in testing for seed in SEEDS])
    finally:
        shutil.rmtree(binaries, ignore_errors=True)
    untested = {p.path for p in packages if not p.test_files}
    return Report(
        findings=tuple(f for c in checks for f in c.findings()),
        alone=sum(len(c.alone) for c in checks),
        complete=frozenset(untested | {c.package.path for c in checks if c.complete()}),
    )
