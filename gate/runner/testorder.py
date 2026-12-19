"""Whether a Go test's result depends on another test of its package, found by running: the test-order row's runner, and
gate/bench/testlist.py's.

A test that needs an earlier test (a package variable it wrote, an environment variable it set, a library it
started) passes in its package's usual order and changes its result when it, or the other one, moves. So each
package's test binary is built once, as `go test` builds it, and every Test, Example and Fuzz function it lists runs in
a process of its own, where no other test ran first; then the whole package runs once for each seed of seeds_for, in
the order `-test.shuffle=<seed>` gives. The seeds are fixed, so a red run repeats. (go shuffles the Test functions; the
fuzz targets' seeds and the examples run after them in their own order.)

Benchmarks are left out: `go test` runs none unless it is asked to, so no result of the suite is theirs, and one run
of each says nothing about its time.

Every run needs its witness, never the exit code alone: a test has passed when the binary exits 0 and printed that
test's own PASS line. A test that fails, skips, times out or never ran is a finding, a skipped subtest too (the unit
row's rule: a skip is never green). The first run of a package that has to be stopped ends that package: its other
runs would each wait out the same limit, so they are left out and the package is not complete. A package that go does
not build, or whose tests cannot be listed, is a finding. A package with no test is complete, with no test to run;
one whose test files hold tests that its binary does not list is a finding.

No test is passed over in silence, so each of these is a finding too, and its package is not complete:
- a listing with a line that is not a test's name: what TestMain prints there without a newline stands before the first
  test's name, which then cannot be read;
- a listing that names a test twice, as when TestMain runs the suite twice: no run of that binary is a first one alone;
- a test that runs in a seed's order and that the listing does not name ("Benchmark" printed before its name makes it
  a benchmark's);
- a test file that this build leaves out, for its build tag, its file name, or a directory or a module that ./... does
  not reach. Only what stands in a testdata directory is none: it is what the tests of the package above it read.
And a run of one test in which another runs as well, as a TestMain can choose, is a finding: it was not alone.

Runs of one package go side by side in its directory, as no `go test` runs them: a test that writes to a fixed path
fails here. Each run has a session of its own, and what is left of its process group is killed when the run ends, when
its time is up and when this process is stopped, so nothing a test starts in its group outlives the run. A KILL lets
this process stop nothing, so the folder that holds the test binaries and the runs' temporary folders belongs to a
second process, in a session of its own (sweep): when the pipe from this one closes, it kills every group with a
command that names the folder, then removes it. Not covered: a process that a test left running, when the KILL comes
between the end of that test's binary and the end of its group; and a `go list`, which ends by itself.

A test must also finish the same subtests alone as in every seed's order, so one that ranges over what another test
filled cannot check less, or other, when it runs alone and still pass. Where they differ the test runs alone once
more: a name both runs alone have must be in the seed's run too, and the names that differ between those two (a
temporary folder's, a process id) are compared with their numbers left out, each as often as it stands there. A run's
temporary folder has a number for its name, so a path in it differs in numbers alone. Not seen: a test that checks
less without a subtest for each check.

A file is the other way one test leans on another, so nothing one run writes is there for the next:
- every run has an empty temporary folder of its own (TMPDIR), removed when the run ends;
- every run must leave its package's directory as it was. What stands there is read before the first run and again
  when each run ends, so a file is seen even when a later run takes it away. A run that ends beside others cannot say
  which of them made a change, so none is blamed yet: the runs that were going are candidates, and once every run of
  every package has ended each candidate runs again by itself, the directory read before and after it. With nothing
  else running, a change is that run's own, and it is named. Where several runs make one change, the one that started
  first is named: it was still going, or had just ended, when the change was first seen, however the runs overlapped.
  A change no candidate makes again is a finding on the package when it still stands at the end (a test makes it only
  once, or another program did); one that is gone was a running test's own file, which it took away.
- a run may write outside its package's directory too, in another package's or in none's. Reading the whole tree after
  every run would cost more than the runs do, so it is read when the tests have all run alone and again after the
  shuffled orders. The time of a file's last change says which runs were going then; they are its candidates, and the
  one that makes the change again is named. Where several runs write one such file, they are tried among those going at
  the last write.
A package's directory is everything beneath it but the directories of the other packages under test. A file that git
tracks, and that held git's bytes before the first run,
differs when its bytes or its mode do, any other file when it was written at all: a run of `go test` before this one,
or beside it, may have left the same bytes. For the same reason a file git does not track "was written", whether or not
it stood there before. Nothing is put back before a run is made again: until a run makes a file again, nothing says
that a run made it and not a person or another program, whose file it would be a loss to remove. A file git ignores is
named when a run is seen writing it and is no finding otherwise, since other programs keep theirs beside the code; a
directory git ignores that stood there before the first run is not read. Not seen: a file under a fixed path outside
the tree, such as /tmp or the home directory; a file or an empty directory that stood there before the first run and
that a test makes only when it is not there; a file that was gone before the first run and that a test removes; an
ignored file that a test makes only when it is not there, wherever it came from; and a file outside a test's package
that is gone again when the whole tree is read.
"""

import collections
import concurrent.futures
import contextlib
import dataclasses
import hashlib
import os
import re
import shutil
import signal
import stat
import subprocess
import sys
import tempfile
import threading
import time
from collections.abc import Callable, Collection, Iterable, Iterator, Mapping, Sequence

from gate import term, wait
from gate.runner import git, jsonstream, proc

# The seeds of -test.shuffle. Between them they run every two tests of a package in both orders, whatever its number of
# tests up to SMALL. A larger package runs in the first LARGE_SEEDS of them alone, as the longest suite takes minutes
# for each: about one pair in sixteen then keeps one order throughout.
SEEDS = (5, 11546, 19163, 18962, 26585, 536, 17554, 11544, 533)
SMALL = 60
LARGE_SEEDS = 5
BUILD_TIMEOUT_S = 900  # one package's test binary, its dependencies not yet compiled
LIST_TIMEOUT_S = 120
QUIT_GRACE_S = 5  # for a stopped Go binary to print its goroutines
STOP_GRACE_S = 2  # when this process is stopped: inside the gate runner's own 5 s grace
CLOCK_STEP_NS = 100_000_000  # more than the kernel lets the clock of a file's times fall behind: 10 ms at most
SWEEP_CAP_S = 60  # for the runs of a killed process to be gone
TAIL_LINES = 30  # shown of each of a failed run's two outputs
NAMES_SHOWN = 5  # of the files or subtests a finding names


def seeds_for(tests: int) -> tuple[int, ...]:
    """The seeds of a package with that many Test functions, the ones go shuffles."""
    return SEEDS if tests <= SMALL else SEEDS[:LARGE_SEEDS]


_LISTED = re.compile(r"(Test|Example|Fuzz|Benchmark)\w*")
# A test in a test file's source; an example is left out, as go lists none that has no output to compare.
_DECLARED = re.compile(r"^func (?!TestMain\()(?:Test|Fuzz|Benchmark)(?![a-z])\w*\(", re.M)
# The end of a test or subtest under -test.v=test2json, which marks go's own lines with ^V: no text a test prints
# reads as one.
_END = re.compile(r"\x16--- (PASS|FAIL|SKIP): (\S+) \(")
_NUMBER = re.compile(r"[0-9]+")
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
    """go could not say which packages a module has, or git which files the tree holds."""


class _Stopped(Exception):
    """The check is being stopped: no run starts."""


@dataclasses.dataclass(frozen=True)
class Package:
    path: str  # its import path
    directory: str  # absolute
    module: str  # its module's directory, relative to the tree's root
    pattern: str  # its directory as a go command in the module names it, ./internal/event
    test_files: tuple[str, ...]  # their names in the directory

    @property
    def rel(self) -> str:
        """Its directory, relative to the tree's root."""
        return os.path.normpath(os.path.join(self.module, self.pattern))


@dataclasses.dataclass(frozen=True)
class Finding:
    """One thing wrong: a line naming the package, the test or the seed, and what happened; the command that repeats
    it in the tree's root; the end of the failing output."""

    package: str  # its import path, "" for the tree outside every package under test
    what: str
    repeat: str
    tail: tuple[str, ...]

    def details(self) -> list[str]:
        return [self.what, f"    repeat: {self.repeat}", *(f"    | {line}" for line in self.tail)]


@dataclasses.dataclass(frozen=True)
class Report:
    findings: tuple[Finding, ...]  # the files left out; then by package, its tests alone, its seeds, its directory
    alone: int  # the tests that ran alone
    complete: frozenset[str]  # the import paths of the packages whose every test was found and every run took place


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

    def tests(self) -> set[str]:
        """The tests that came to their end, or a subtest of theirs did."""
        return {n.partition("/")[0] for n in self.ends()}

    def subtests(self, name: str) -> set[str]:
        """The subtests of the test that came to their end, at every depth."""
        return {n for n in self.ends() if n.startswith(f"{name}/")}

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
    """Child processes, at most at_once at a time, each with its output in files under out_dir and its temporary
    folder under tmp_dir, which holds nothing else with a number for its name."""

    def __init__(self, at_once: int, env: Mapping[str, str], out_dir: str, tmp_dir: str) -> None:
        self._at_once = at_once
        self._env = dict(env)
        self._out_dir = out_dir
        self.tmp_dir = tmp_dir
        self._lock = threading.Lock()
        self._live: dict[int, proc.Group] = {}  # by run number
        self._started = 0
        self._stopped = False

    def run(self, argv: Sequence[str], cwd: str, timeout_s: float) -> Ended:
        """Run argv to its end in a session of its own, with an empty temporary folder of its own; nothing of its
        group is left when this returns, and the folder is gone. Past timeout_s the group gets a QUIT, at which a Go
        binary prints where each goroutine waits, then a KILL."""
        group = proc.Group()
        with self._lock:
            if self._stopped:
                raise _Stopped
            self._started += 1
            number = self._started
            self._live[number] = group
        out, err = (os.path.join(self._out_dir, f"run{number}.{stream}") for stream in ("stdout", "stderr"))
        tmp = os.path.join(self.tmp_dir, str(number))
        try:
            os.mkdir(tmp, 0o700)
            child = group.spawn(argv, cwd=cwd, env={**self._env, "PWD": cwd, "TMPDIR": tmp}, stdout=out, stderr=err)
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
            shutil.rmtree(tmp, ignore_errors=True)  # what cannot be removed now goes with tmp_dir

    def map[T, R](self, work: Callable[[T], R], items: Iterable[T], at_once: int | None = None) -> list[R]:
        """work(item) for each item in threads, at_once of them at a time when it is given, in the items' order. The
        runs go on in threads, so a SIGTERM, which raises in the main thread, never loses a child between its start
        and its group being held. The main thread, the one a stop raises in, hands an item to the pool only once a
        running one has ended, so no worker ever holds a queued item: an item that ends while the stop is being
        handled lets none start before _stop forbids every run."""
        limit = at_once or self._at_once
        pool = concurrent.futures.ThreadPoolExecutor(max_workers=limit)
        futures: list[concurrent.futures.Future[R]] = []
        running: set[concurrent.futures.Future[R]] = set()
        try:
            for item in items:
                if len(running) == limit:
                    running -= term.wait_for_any(running)  # in slices: a long wait slept through a pending stop
                futures.append(pool.submit(work, item))
                running.add(futures[-1])
            term.wait_for_futures(running)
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


_REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
_SWEEP = "import sys; sys.path.insert(0, sys.argv[1]); from gate.runner import testorder; testorder.sweep(sys.argv[2])"


def sweep(where: str) -> None:
    """The second process's work: make a temporary folder in where, print its name and wait for stdin to close, which it
    does however the first process ends. Then kill what still runs from the folder, and remove it."""
    with tempfile.TemporaryDirectory(prefix="testorder-", dir=where, ignore_cleanup_errors=True) as folder:
        print(folder, flush=True)
        sys.stdin.read()

        def gone() -> bool:
            argv = ["ps", "-A", "-ww", "-o", "pgid=,command="]
            listed = subprocess.run(argv, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, check=True).stdout
            groups = {int(line.split()[0]) for line in listed.splitlines() if os.fsencode(folder) in line}
            for group in groups:
                with contextlib.suppress(ProcessLookupError, PermissionError):
                    os.killpg(group, signal.SIGKILL)
            return not groups

        wait.until("the runs of a killed process to be gone", gone, cap_s=SWEEP_CAP_S)


@contextlib.contextmanager
def _runs(at_once: int, env: Mapping[str, str], out_dir: str) -> Iterator[Runs]:
    """Runs whose temporary folders are outside the tree, where a test that runs go or git in its own finds no module
    and no repository above it. Leaving the block removes them."""
    argv = [sys.executable, "-I", "-B", "-c", _SWEEP, _REPO, tempfile.gettempdir()]
    with term.popen(argv, stdin=subprocess.PIPE, stdout=subprocess.PIPE) as sweeper:
        folder = os.fsdecode(sweeper.stdout.readline()).removesuffix("\n")
        if not folder:
            raise RuntimeError("the process that keeps the temporary folder did not start")
        yield Runs(at_once, env, out_dir, folder)


def list_packages(
    root: str, module: str, patterns: Sequence[str], env: Mapping[str, str], out_dir: str
) -> list[Package]:
    """The packages of one module of the tree at root that patterns match, sorted; a package go cannot load, and
    patterns that match nothing, are a ListFailed."""
    where = os.path.join(root, module) if module != "." else root
    argv = ["go", "list", "-json=ImportPath,Dir,TestGoFiles,XTestGoFiles", *patterns]
    with _runs(1, env, out_dir) as runs:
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
    return f"CGO_ENABLED=0 go {module}test {' '.join(('-count=1', '-v', *flags, package.pattern))}"


_SHUFFLE = "-test.shuffle="  # the flag that makes a run one of the whole package in a seed's order


def _alone(name: str) -> str:
    """The flag that makes a run one of the test alone."""
    return f"-test.run=^{name}$"


def _label(flag: str) -> str:
    """The run as a finding names it: its test, or its seed's order."""
    if flag.startswith(_SHUFFLE):
        return f"its run shuffled with seed {flag.removeprefix(_SHUFFLE)}"
    return flag.removeprefix("-test.run=^").removesuffix("$")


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
    if others := ended.tests() - {name}:
        return f"is not alone when it runs alone: {_some(others)} runs too"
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


def _beyond(names: Iterable[str], others: Iterable[str]) -> list[str]:
    """The names that others have no match for, each of others matching one: a name with the same text once the numbers
    are left out of both."""
    matches = collections.Counter(_NUMBER.sub("#", n) for n in others)
    left = []
    for name in sorted(names):
        text = _NUMBER.sub("#", name)
        if matches[text] > 0:
            matches[text] -= 1
        else:
            left.append(name)
    return left


def subtest_differences(alone: set[str], again: set[str], suite: set[str]) -> tuple[list[str], list[str]]:
    """The subtests that only the suite's run has, and those that only the run alone has; again is a second run alone,
    which shows the names that differ from run to run."""
    fixed = alone & again
    changing, rest = alone - fixed, suite - fixed
    return _beyond(rest, changing), [*sorted(fixed - suite), *_beyond(changing, rest)]


def _some(names: Collection[str]) -> str:
    """The names, sorted, the first NAMES_SHOWN of them in full."""
    shown = sorted(names)
    more = len(shown) - NAMES_SHOWN
    return ", ".join(shown[:NAMES_SHOWN]) + (f" and {more} more" if more > 0 else "")


def _it(names: Collection[str]) -> str:
    return "it" if len(names) == 1 else "them"


class _Tree:
    """What git says of the tree at root, read once before the first run."""

    def __init__(self, root: str) -> None:
        self.root = root
        try:
            self.tracked = frozenset(git.ls_files(["."], cwd=root))
        except git.GitError as e:
            raise ListFailed(f"{root}: {e}") from e
        there = self._git("ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "*_test.go")
        self.test_files = sorted(p for p in there if os.path.lexists(os.path.join(root, p)))  # not those git ignores
        ignored = self._git("ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
        self.unread = frozenset({".git", *(p.rstrip("/") for p in ignored if p.endswith("/"))})
        self.edited = frozenset(self._git("diff", "--name-only", "--relative", "-z"))  # tracked, and not as git has it

    def ignored(self, paths: Collection[str]) -> set[str]:
        """Those of the paths that git ignores."""
        return set(self._git("check-ignore", "-z", "--stdin", given=paths)) if paths else set()

    def _git(self, *args: str, given: Iterable[str] = ()) -> list[str]:
        """What a git command that ends its every output in a NUL prints, the paths given on its stdin."""
        stdin = "".join(f"{path}\0" for path in given).encode("utf-8", errors="surrogateescape")
        done = subprocess.run(["git", *args], cwd=self.root, input=stdin, capture_output=True)
        if done.returncode not in (0, 1):  # check-ignore exits 1 when git ignores none
            raise ListFailed(f"{self.root}: git {args[0]}: exit {done.returncode}")
        return [p for p in done.stdout.decode("utf-8", errors="surrogateescape").split("\0") if p]


type _Entry = tuple[int, ...]  # of a file: its mode, size, inode and ctime, which no program sets; a directory's mode


class _Directory:
    """The files at and beneath rel but for the directories in apart, and how they differ from when this was made."""

    def __init__(self, tree: _Tree, rel: str, apart: Collection[str]) -> None:
        self._tree = tree
        self.root = tree.root
        self._rel = rel
        self._apart = frozenset(apart) | tree.unread
        self._first = self.read()
        self._digests = {p: self._digest(p) for p in self._first if p in tree.tracked and p not in tree.edited}

    def holds(self, path: str) -> bool:
        """Whether the path is one that read can find."""
        beneath = self._rel == "." or path.startswith(f"{self._rel}/")
        return beneath and not any(path == p or path.startswith(f"{p}/") for p in self._apart)

    def read(self) -> dict[str, _Entry]:
        """Each file and directory by its path from the tree's root."""
        found: dict[str, _Entry] = {}
        waiting = [self._rel]
        while waiting:
            directory = waiting.pop()
            prefix = "" if directory == "." else f"{directory}/"
            # A test running now may take a directory or a file away while it is read.
            entries: list[os.DirEntry[str]] = []
            with contextlib.suppress(FileNotFoundError):
                entries = list(os.scandir(os.path.join(self._tree.root, directory)))
            for entry in entries:
                path = prefix + entry.name
                if path in self._apart:
                    continue
                with contextlib.suppress(FileNotFoundError):
                    st = entry.stat(follow_symlinks=False)
                    if stat.S_ISDIR(st.st_mode):
                        found[path] = (st.st_mode,)
                        waiting.append(path)
                    else:
                        found[path] = (st.st_mode, st.st_size, st.st_ino, st.st_ctime_ns)
        return found

    def _digest(self, path: str) -> bytes:
        """Of a file's bytes, or of where a link points."""
        full = os.path.join(self._tree.root, path)
        try:
            if os.path.islink(full):
                return os.fsencode(os.readlink(full))
            with open(full, "rb") as f:
                return hashlib.file_digest(f, "sha256").digest()
        except OSError:
            return b""  # gone, or not a file that can be read: it differs from what stood there

    def changes(self, now: Mapping[str, _Entry]) -> dict[str, str]:
        """How each path of now differs from the first reading, in words that are the same when an earlier run had made
        the change already. A directory is listed only when no change beneath it is."""
        found: dict[str, str] = {}
        if now == self._first:
            return found
        for path in sorted(self._first.keys() | now.keys(), reverse=True):  # what is beneath a directory, before it
            before, after = self._first.get(path), now.get(path)
            if before == after or any(p.startswith(f"{path}/") for p in found):
                continue
            if after is None:
                found[path] = "is gone"
            elif stat.S_ISDIR(after[0]):
                found[path] = "appeared" if before is None else "changed"
            elif path not in self._tree.tracked:
                found[path] = "was written"
            elif before is None or before[0] != after[0] or self._digests.get(path) != self._digest(path):
                found[path] = "changed"
        return found


def _changed(changes: Mapping[str, str]) -> str:
    return _some([f"{path} {how}" for path, how in changes.items()])


class _Check:
    """One package's binary, its tests, and what its runs showed."""

    def __init__(
        self,
        package: Package,
        binary: str,
        limits: Limits,
        directory: _Directory,
        whole: _Directory,
        clock: Callable[[], int] = time.time_ns,
    ) -> None:
        self.package = package
        self.directory = directory  # the package's
        self.whole = whole  # the tree
        self._clock = clock  # in ns since the epoch, as a file's times are
        self.binary = binary
        self.limits = limits
        self.names: list[str] = []
        self.broken: Finding | None = None  # not built, or its tests not listed
        self.hung = threading.Event()
        self.alone: dict[str, Ended] = {}
        self.shuffled: dict[int, Ended] = {}
        self._lock = threading.Lock()
        self._going: set[str] = set()  # the flag of each run that has not been read after
        self._times: dict[str, tuple[int, int]] = {}  # when each run started and ended
        self._seen: dict[str, list[str]] = {}  # each changed path: the runs going when it was first seen, as started
        self._again: dict[str, Ended] = {}  # the runs made again by themselves
        self._changes: dict[str, dict[str, str]] = {}  # what each of those changes in the directory
        self._elsewhere: dict[str, dict[str, str]] = {}  # and outside it
        self._strays: dict[str, dict[str, str]] = {}  # of those outside, the ones that are put down to the run
        self._maker: dict[str, str] = {}  # each changed path: the first run that makes the change again
        self._subtests: dict[str, str] = {}  # by test: how its subtests alone differ from a seed's
        self._left: dict[str, str] = {}  # the changes that stand at the end and that none of its runs makes again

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
        lines = listed.out.splitlines()
        sources = (_read(os.path.join(package.directory, name)) for name in package.test_files)
        what = ""
        if unread := [line for line in lines if not _LISTED.fullmatch(line)]:
            what = f"{package.path}: its test listing holds a line that is no test's name: {unread[0]!r}"
        elif len(set(lines)) < len(lines):
            twice = next(line for line, count in collections.Counter(lines).items() if count > 1)
            what = f"{package.path}: its test listing names {twice} more than once"
        elif not lines and any(_DECLARED.search(source) for source in sources):
            # A TestMain that never calls m.Run: go test says ok and runs nothing.
            what = f"{package.path}: its test files hold tests, and its test binary lists none"
        if what:
            self.broken = Finding(package.path, what, _repeat(package, "-list", "'.*'"), listed.tail())
            return
        self.names = [line for line in lines if not line.startswith("Benchmark")]

    def seeds(self) -> tuple[int, ...]:
        return seeds_for(sum(name.startswith("Test") for name in self.names))

    def _flags(self) -> list[str]:
        """The flag of each run, in the order they start."""
        return [*map(_alone, self.names), *(f"{_SHUFFLE}{seed}" for seed in self.seeds())]

    def _run(self, runs: Runs, flag: str) -> Ended | None:
        """One run of the binary as `go test -json` makes it; None once a run of this package hung."""
        if self.hung.is_set():
            return None
        timeout_s = self.limits.shuffled_s if flag.startswith(_SHUFFLE) else self.limits.alone_s
        argv = [self.binary, "-test.v=test2json", "-test.paniconexit0", "-test.count=1", f"-test.timeout={timeout_s}s"]
        ended = runs.run([*argv, flag], self.package.directory, timeout_s + self.limits.margin_s)
        if ended.timed_out():
            self.hung.set()
        return ended

    def _run_beside(self, runs: Runs, flag: str) -> Ended | None:
        """A run beside others of its package: what differs in the directory when it ends is put down to every run
        that was going, for settle to tell them apart."""
        with self._lock:
            self._going.add(flag)
        start = self._clock()
        try:
            return self._run(runs, flag)
        finally:
            with self._lock:
                self._times[flag] = (start, self._clock())
                for path in self.directory.changes(self.directory.read()):
                    if path not in self._seen:
                        self._seen[path] = [f for f in self._flags() if f in self._going]
                self._going.remove(flag)

    def run_alone(self, runs: Runs, name: str) -> None:
        ended = self._run_beside(runs, _alone(name))
        if ended is not None:
            self.alone[name] = ended

    def run_shuffled(self, runs: Runs, seed: int) -> None:
        ended = self._run_beside(runs, f"{_SHUFFLE}{seed}")
        if ended is not None:
            self.shuffled[seed] = ended

    def _run_again(self, runs: Runs, flag: str) -> Ended | None:
        """The run by itself, once, and what it changes; None once a run of this package hung."""
        if flag not in self._again:
            before = self.whole.read()
            ended = self._run(runs, flag)
            if ended is None:
                return None
            now = self.whole.read()
            changes = {p: how for p, how in self.whole.changes(now).items() if before.get(p) != now.get(p)}
            self._again[flag] = ended
            self._changes[flag] = {p: how for p, how in changes.items() if self.directory.holds(p)}
            self._elsewhere[flag] = {p: how for p, how in changes.items() if not self.directory.holds(p)}
        return self._again[flag]

    def going_at(self, when: int) -> list[str]:
        """The flags of the runs going at that time, as they started. The clock that a file's times come from moves in
        steps, so a file written at once may be a little older than its run."""
        times = ((flag, self._times.get(flag)) for flag in self._flags())
        return [flag for flag, t in times if t is not None and t[0] - CLOCK_STEP_NS <= when <= t[1]]

    def makes_again(self, runs: Runs, flag: str, path: str) -> bool:
        """Once no other run is going: whether the run by itself changes the path, which is outside the package's
        directory; it is then put down to the run."""
        self._run_again(runs, flag)
        how = self._elsewhere.get(flag, {}).get(path)
        if how is None:
            return False
        self._strays.setdefault(flag, {})[path] = how
        return True

    def made(self) -> set[str]:
        """The changed paths that are put down to a run."""
        return self._maker.keys() | {path for strays in self._strays.values() for path in strays}

    def settle(self, runs: Runs) -> None:
        """Once no other run is going: make again the runs a change was put down to, until one makes it, and the runs
        alone whose subtests are not the suite's."""
        left = self.directory.changes(self.directory.read())
        for path, flags in self._seen.items():
            for flag in flags:
                self._run_again(runs, flag)
                if path in self._changes.get(flag, {}):
                    self._maker[path] = flag
                    break
        self._left = {path: how for path, how in left.items() if path not in self._maker}
        for name, alone in self.alone.items():
            if not alone_problem(name, alone):
                self._compare_subtests(runs, name, alone)

    def _compare_subtests(self, runs: Runs, name: str, alone: Ended) -> None:
        """Against the first seed's run that has others; a run with a problem of its own may have stopped early."""
        ours = alone.subtests(name)
        for seed, shuffled in sorted(self.shuffled.items()):
            theirs = shuffled.subtests(name)
            if ours == theirs or shuffled_problem(seed, self.names, shuffled):
                continue
            again = self._run_again(runs, _alone(name))
            lost, extra = subtest_differences(ours, again.subtests(name) if again else ours, theirs)
            if lost or extra:
                sides = [
                    f"{side}: {_some(names)}" for side, names in (("not alone", lost), ("only alone", extra)) if names
                ]
                self._subtests[name] = f"runs other subtests alone than shuffled with seed {seed}: {'; '.join(sides)}"
                return

    def findings(self, known: Collection[str] = ()) -> list[Finding]:
        """Its findings; a change left at the end is none when known holds its path: git ignores it, or it is put down
        to a run of another package."""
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
        if unlisted := self._unlisted():
            seed, names = next(iter(unlisted.items()))
            what = f"runs {_some(names)} shuffled with seed {seed}, and its test listing does not name {_it(names)}"
            found.append(Finding(path, f"{path}: {what}", _repeat(self.package, "-list", "'.*'"), ()))
        for name, differ in sorted(self._subtests.items()):
            repeat = _repeat(self.package, "-run", f"'^{name}$'")
            found.append(Finding(path, f"{path}: {name} {differ}", repeat, ()))
        return found + self._left_behind({p: how for p, how in self._left.items() if p not in known})

    def _unlisted(self) -> dict[int, set[str]]:
        """By seed, the tests its run held that the listing does not name: none of them ran alone."""
        ran = {seed: ended.tests() - set(self.names) for seed, ended in sorted(self.shuffled.items())}
        return {seed: names for seed, names in ran.items() if names}

    def _left_behind(self, left: Mapping[str, str]) -> list[Finding]:
        """A finding for each run that changes the package's directory or files outside it, and one for the changes
        left, which no run makes again. A run that makes again only what is put down to an earlier one has none:
        whether it ran again at all depends on which runs were going."""
        path = self.package.path
        found = []
        for flag in self._flags():
            changes = self._changes.get(flag, {})
            if any(self._maker.get(changed, flag) == flag for changed in changes):
                what = f"{path}: {_label(flag)} changes its package's directory: {_changed(changes)}"
                found.append(Finding(path, what, self._repeat_of(flag), ()))
            if strays := self._strays.get(flag):
                what = f"{path}: {_label(flag)} changes files outside its package's directory: {_changed(strays)}"
                found.append(Finding(path, what, self._repeat_of(flag), ()))
        if left and not self.hung.is_set():  # a run stopped from outside never cleans up after itself
            going = {_label(flag) for changed in left for flag in self._seen.get(changed, ())}
            when = f"{_some(going)} ran" if going else "none of its runs was going"
            again = ", which does not change it when it runs again" if len(going) == 1 else ""
            again = ", none of which changes it when it runs again" if len(going) > 1 else again
            what = f"{path}: its directory changed while {when}{again}: {_changed(left)}"
            found.append(Finding(path, what, _repeat(self.package), ()))
        return found

    def _repeat_of(self, flag: str) -> str:
        if flag.startswith(_SHUFFLE):
            return _repeat(self.package, f"-shuffle={flag.removeprefix(_SHUFFLE)}")
        return _repeat(self.package, "-run", f"'^{_label(flag)}$'")

    def complete(self) -> bool:
        return self.broken is None and not self.hung.is_set() and not self._unlisted()


def check(
    packages: Sequence[Package],
    *,
    root: str,
    env: Mapping[str, str],
    out_dir: str,
    at_once: int,
    limits: Limits = LIMITS,
    directories: Collection[str] | None = None,
) -> Report:
    """Build each package's test binary, run each of its tests alone and the package once per seed, at most at_once
    processes at a time. Every test file of the tree must be one of the packages'; when packages are only a part of the
    tree's, directories names the ones whose test files must be."""
    tested = [p for p in packages if p.test_files]
    tree = _Tree(root)
    left_out = _left_out(packages, tree, directories)
    own = os.path.relpath(os.path.realpath(out_dir), os.path.realpath(root))
    whole = _Directory(tree, ".", {own})
    apart = {p.rel for p in tested} | {own}
    outside = _Directory(tree, ".", apart) if "." not in apart else None  # what no package under test holds
    with _runs(at_once, env, out_dir) as runs:
        binaries = os.path.join(runs.tmp_dir, "bin")
        os.mkdir(binaries)
        checks = [
            _Check(p, os.path.join(binaries, f"{i}.test"), limits, _Directory(tree, p.rel, apart - {p.rel}), whole)
            for i, p in enumerate(tested)
        ]
        runs.map(lambda c: c.build(runs, root), checks)
        runs.map(lambda item: item[0].run_alone(runs, item[1]), [(c, name) for c in checks for name in c.names])
        going: dict[str, list[tuple[_Check, str]]] = {}
        _last_written(going, checks, whole)
        testing = [c for c in checks if c.broken is None]  # one that lists no test too: a run shows the one it hides
        runs.map(lambda item: item[0].run_shuffled(runs, item[1]), [(c, seed) for c in testing for seed in c.seeds()])
        _last_written(going, checks, whole)
        runs.map(lambda c: c.settle(runs), testing, at_once=1)
        settled = {path for c in checks for path in c.made()}
        strays = [(path, candidates) for path, candidates in going.items() if path not in settled]
        runs.map(lambda item: any(c.makes_again(runs, flag, item[0]) for c, flag in item[1]), strays, at_once=1)
    known = {path for c in checks for path in c.made()} | tree.ignored(whole.changes(whole.read()))
    findings = left_out + [f for c in checks for f in c.findings(known)]
    if outside is not None:
        findings += _outside(outside, known)
    untested = {p.path for p in packages if not p.test_files}
    complete = untested | {c.package.path for c in checks if c.complete()}
    return Report(
        findings=tuple(findings),
        alone=sum(len(c.alone) for c in checks),
        complete=frozenset(complete - {f.package for f in left_out}),
    )


def _last_written(going: dict[str, list[tuple[_Check, str]]], checks: Sequence[_Check], whole: _Directory) -> None:
    """Add to going, for each path of the tree that has changed, the runs going when it was last written."""
    for path in whole.changes(whole.read()):
        with contextlib.suppress(FileNotFoundError):  # it is gone, and no time says since when
            when = os.lstat(os.path.join(whole.root, path)).st_ctime_ns
            candidates = [(c, flag) for c in checks if not c.directory.holds(path) for flag in c.going_at(when)]
            going.setdefault(path, []).extend(candidates)


def _left_out(packages: Sequence[Package], tree: _Tree, directories: Collection[str] | None) -> list[Finding]:
    """A finding for each directory, of directories when they are given, with a test file that is no package's."""
    built = {os.path.normpath(os.path.join(p.rel, name)) for p in packages for name in p.test_files}
    by_directory: dict[str, list[str]] = {}
    for path in tree.test_files:
        directory = os.path.dirname(path) or "."
        judged = directories is None or directory in directories
        if judged and path not in built and "testdata" not in path.split("/"):
            by_directory.setdefault(directory, []).append(path)
    names = {p.rel: p.path for p in packages}
    found = []
    for directory, paths in sorted(by_directory.items()):
        package = names.get(directory, f"./{directory}")
        what = f"{package}: this build leaves out {_some(paths)}: no test in {_it(paths)} runs"
        chdir = "" if directory == "." else f"-C {directory} "
        repeat = f"CGO_ENABLED=0 go {chdir}list -f '{{{{.TestGoFiles}}}} {{{{.XTestGoFiles}}}}' ."
        found.append(Finding(package, what, repeat, ()))
    return found


def _outside(directory: _Directory, known: Collection[str]) -> list[Finding]:
    """The finding on the tree outside every package under test, when a path changed there that known does not hold."""
    changes = {path: how for path, how in directory.changes(directory.read()).items() if path not in known}
    if not changes:
        return []
    what = f"the tree: its files outside the tested packages' directories changed: {_changed(changes)}"
    return [Finding("", what, "git status", ())]
