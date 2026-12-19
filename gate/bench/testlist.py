"""testlist: the Go and Python test ids of two revisions, compared.

Run as `python3.15 -I -B <proof-worktree>/gate/bench/testlist.py <before-rev> <after-rev>` with the repo under test as
the working directory: its own tree's root goes first on sys.path, so `gate.bench.mutate` is the pinned tree's,
while the worktrees are made from the repo under test. In each revision's worktree: `go test -list '.*' ./...` in
the root module and in gate/proofs (a name line belongs to the next `ok` line's package: `go:<pkg>.<Test>`),
then every tracked gate/**/test_*.py loaded by unittest and walked to each `TestCase.id()` (`py:<id>`).

With `--map <map.json>`... (each read with rename_map.load_map at <after-rev>, several composed in the order given),
the before ids are mapped first: renamed and moved tests take their new ids (a Python test its class's new name and
its method's new name, an inherited run the new name of the method it inherits, under its own class), removed tests and
inherited runs are dropped, and a changed test's listed successors replace it (id_map_of, compare_ids,
successor_findings). Then the
touched tests run at both sides for their subtests (each Go package holding a changed test file or a mapped test,
each Python test module that changed, holds a mapped test, imports a changed module, or may read a changed file as data
(py_readers), or imports a module that may): a test failing or skipped at
either side is exit 2, a subtest lost or gained outside the changed tests is exit 1 (a Python subtest whose parameters
name a test the map removes may go with it), and gate/timing.json's and
gate/nets.json's ids are judged under the map. Each of those Go packages also runs as the nightly test-order row runs
it (gate/runner/testorder.py), at both sides: every test alone, and the package shuffled with the row's seeds. A test
that leans on another test of its package may pass where it stands and change its result once a commit moves either, so
any finding of those runs is exit 2, naming the side. --no-subtests leaves every run out. The Python test modules run
up to `--jobs <n>` at once (by default the gate's worker count: VORSAR_CEP_WORKERS, else the CPUs; `--jobs 1` runs one
at a time), and their results are taken in the modules' order, so every verdict and line is that of one at a time.

Exit 0: the lists are equal. Exit 1: one `testlist: - <id>` / `testlist: + <id>` line per id, removed first, then
each changed test's finding. Exit 2: a listing could not be made (a go test -list that failed, an unparsable line, a
module that does not import, a git or worktree failure, an empty list at either side), a map the comparer refuses
(`testlist: map <path>: <text>`), or any other failure, as `testlist: <reason>`.
"""

import ast
import collections
import contextlib
import dataclasses
import json
import os
import re
import signal
import subprocess
import sys
import tempfile
import time
from collections.abc import Callable, Collection, Mapping, Sequence

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))

from gate import term
from gate.bench import gorun, mutate, rename_map
from gate.runner import env, testorder, workers

GO_TIMEOUT_S = 900.0  # a cold build of every test binary of a module
PY_TIMEOUT_S = 300.0  # the Python listing: every test module imported, none run
# The Python subtest run takes its modules up to --jobs at a time, each in a process of its own under a wall-clock cap
# of its own, counted from its start: a base, the headroom of a slower CI runner, plus the budget of its kind
# (py_module_timeout_s). So a module that hangs is named when its cap ends, whatever the number of modules. A gate test
# module runs in seconds; the slowest that import testlist take 72 s (test_testlist) on a laptop. A proof driver runs
# whole nested gate runs:
# test_smells_planted takes 251 s, the API rows' driver 40 s on a laptop, and on CI each driver ends within its proofs
# row's 600 s while sharing the runner with the row's other drivers. 900 s is a driver test's own ceiling
# (gate/proofs/drivers/support.py).
PY_RUN_BASE_S = 300.0
PY_MODULE_S = 120.0
PY_DRIVER_MODULE_S = 900.0
PROOF_DRIVERS = "gate.proofs.drivers."  # the package of the proof drivers, as a dotted prefix
GIT_TIMEOUT_S = 60.0
GO_MODULE_DIRS = (".", "gate/proofs")  # the repo's two Go modules, relative to the worktree's root
_GO_LIST_PACKAGE_LINE = re.compile(r"(ok|\?)\s+(\S+)(?:\s.*)?")
_GO_LIST_TEST_NAME = re.compile(r"[^\W\d]\w*")

# Run in the worktree as `python3.15 -I -B -c PY_LISTING_PROGRAM <result-file> <dotted>...`: -I keeps the working
# directory off sys.path, so the worktree's root goes first by hand. The result is a file, so a module printing at
# import cannot corrupt it. Its inherits holds each test whose method another class defines (the first class of its
# resolution order holding the method's name), as that class's id of the method.
PY_LISTING_PROGRAM = """\
import json, os, sys, unittest
sys.path.insert(0, os.getcwd())
loader = unittest.defaultTestLoader
ids, failed, inherits = [], [], {}
def defining(test):
    name = getattr(test, "_testMethodName", None)
    for klass in type(test).__mro__ if name else ():
        if name in vars(klass):
            return f"{klass.__module__}.{klass.__qualname__}.{name}"
    return None
def walk(suite):
    for test in suite:
        if isinstance(test, unittest.TestSuite):
            walk(test)
        elif isinstance(test, unittest.loader._FailedTest):
            failed.append(test.id())
        else:
            ids.append(test.id())
            source = defining(test)
            if source is not None and source != test.id():
                inherits[test.id()] = source
for name in sys.argv[2:]:
    try:
        walk(loader.loadTestsFromName(name))
    except BaseException as e:
        failed.append(f"{name}: {type(e).__name__}: {e}")
failed += [error.strip().splitlines()[-1] for error in loader.errors if error.strip()]
with open(sys.argv[1] + ".tmp", "w", encoding="utf-8") as f:
    json.dump({"ids": ids, "failed": failed, "inherits": inherits}, f)
os.rename(sys.argv[1] + ".tmp", sys.argv[1])
"""


# The module whose packages a go: test id names; a Go directory's import path is this module's path joined to it.
GO_MODULE = "github.com/vorsar/cep"


class Failure(Exception):
    """Exit 2: a listing could not be made, a run did not pass, or a map the comparer refuses. details, when there
    are any, are printed above the reason, which stays the output's last line."""

    def __init__(self, reason: str, details: Sequence[str] = ()) -> None:
        super().__init__(reason)
        self.details = tuple(details)


def canonical_id(test_id: str) -> str:
    """The id itself when it holds rule 17.1's canonical form (rename_map.test_id_problem: go:<import path of
    GO_MODULE>.<test function>, py:<module>.<Class>.<test method>); else a Failure."""
    if rename_map.test_id_problem(test_id):
        raise Failure(f"not a test id: {test_id}")
    return test_id


@dataclasses.dataclass(frozen=True)
class IdMap:
    """What a sequence of maps does to the before ids: each renamed or moved id's new id (keyed by the before id), each
    removed id's what, every id a changed entry names, a changed id's successors (its into), and the (old, new)
    contents of each subtest literal a test id runs."""

    renamed: Mapping[str, str] = dataclasses.field(default_factory=dict)
    removed: Mapping[str, str] = dataclasses.field(default_factory=dict)
    changed: frozenset[str] = frozenset()
    successors: Mapping[str, frozenset[str]] = dataclasses.field(default_factory=dict)
    literals: Mapping[str, tuple[tuple[str, str], ...]] = dataclasses.field(default_factory=dict)


def _go_import_path(directory: str) -> str:
    return GO_MODULE if directory == "." else f"{GO_MODULE}/{directory}"


def _go_test_name(name: str) -> bool:
    return rename_map.is_test_function_name(name) and name != "TestMain"


def _under(ids: Collection[str], prefix: str, new_prefix: str) -> dict[str, str]:
    """Each id starting prefix, with prefix replaced by new_prefix."""
    return {i: new_prefix + i.removeprefix(prefix) for i in ids if i.startswith(prefix)}


def _stage_renames(
    m: rename_map.RenameMap, current: Collection[str], inherits: Mapping[str, str]
) -> tuple[dict[str, str], list[str]]:
    """One map's id renames over the current ids, and the old ids it names one by one (each must be a test). A
    packages entry moves every test of the package and of each package under it. A Python test id takes its class
    entry's new class name and its method entry's new method name together, whichever entry comes first; a current id
    inherits keys (an inherited run, onto the current id of the method it runs) takes its method's new name under its
    own class."""
    renames: dict[str, str] = {}
    named: list[str] = []
    for g in m.go:
        head, _, last = g.pkg.rpartition("/")
        pkg = f"{head}/{last.removesuffix('_test')}" if head else last.removesuffix("_test")
        if len(g.path.scope) == 1 and not g.path.has_local and _go_test_name(g.object):
            old = f"go:{pkg}.{g.object}"
            renames[old] = f"go:{pkg}.{g.to}"
            named.append(old)
    for pkg in m.packages:
        old_path, new_path = _go_import_path(pkg.from_), _go_import_path(pkg.to)
        renames |= _under(current, f"go:{old_path}.", f"go:{new_path}.")
        renames |= _under(current, f"go:{old_path}/", f"go:{new_path}/")
    by_class: dict[str, str] = {}  # each id under a renamed class -> its id under the new class name
    method_to: dict[str, str] = {}  # each renamed test method's old id -> its new method name
    for p in m.py:
        if not rename_map.is_test_module(p.module) or p.path.has_local:
            continue
        if len(p.path.scope) == 1:
            by_class |= _under(current, f"py:{p.module}.{p.object}.", f"py:{p.module}.{p.to}.")
        elif len(p.path.scope) == 2 and p.path.scope[1].startswith("test"):
            old = f"py:{p.module}.{p.object}"
            method_to[old] = p.to
            named.append(old)
    for i in sorted(current):
        method = method_to.get(i) or method_to.get(inherits.get(i, ""))
        if method:
            renames[i] = f"{by_class.get(i, i).rpartition('.')[0]}.{method}"
        elif i in by_class:
            renames[i] = by_class[i]
    for f in m.files:
        if f.from_.endswith(".py"):
            old_mod, new_mod = (x.removesuffix(".py").replace("/", ".") for x in (f.from_, f.to))
            renames |= _under(current, f"py:{old_mod}.", f"py:{new_mod}.")
    for mv in m.moves:
        if rename_map.is_py_module(mv.from_):
            if rename_map.is_test_module(mv.to):
                for c in mv.decls:
                    renames |= _under(current, f"py:{mv.from_}.{c}.", f"py:{mv.to}.{c}.")
            continue
        for d in mv.decls:
            name = d.rpartition("/")[2].partition(".")[2]
            if "." not in name and _go_test_name(name):
                old = f"go:{_go_import_path(mv.from_)}.{name}"
                renames[old] = f"go:{_go_import_path(mv.to)}.{name}"
                named.append(old)
    return renames, named


def _stage_refusal(
    m: rename_map.RenameMap, current: set[str], renames: Mapping[str, str], named: Sequence[str], before_rev: str
) -> str:
    """The id map's refusals of one map, in order: two ids onto one, a named id that is no test, a renamed id also
    removed, a changed id also renamed, a successor the map does not list."""
    sources: dict[str, list[str]] = collections.defaultdict(list)
    for i in current:
        sources[renames.get(i, i)].append(i)
    for target in sorted(sources):
        if len(sources[target]) > 1:
            a, b = sorted(sources[target])[:2]
            return f"{a} and {b} both map onto {target}"
    for i in [*named, *(r.id for r in m.removed)]:
        if i not in current:
            return f"{i} is not a test at {before_rev}"
    for r in m.removed:
        if r.id in renames:
            return f"{r.id} is renamed and removed"
    changed = {c.id for c in m.changed}
    for c in m.changed:
        if c.id in renames or c.id in renames.values():
            return f"{c.id} is changed and renamed; a body change is its own commit"
    for c in m.changed:
        for s in c.into:
            if s != c.id and s not in changed:
                return f"changed {c.id}: into {s} is not a changed entry of this map"
    return ""


def literal_contents(text: str) -> str:
    """A string literal's contents (Go's raw `...` or an interpreted or Python literal); the text itself otherwise."""
    if len(text) >= 2 and text[0] == text[-1] == "`":
        return text[1:-1]
    try:
        value = ast.literal_eval(text)
    except ValueError, SyntaxError:
        return text
    return value if isinstance(value, str) else text


def id_map_of(
    maps: Sequence[tuple[str, rename_map.RenameMap]],
    before_ids: Collection[str],
    *,
    before_rev: str = "the before revision",
    inherits: Mapping[str, str] | None = None,
) -> IdMap:
    """The id map of maps applied in order to before_ids (a later map reads the earlier maps' result); a map the
    comparer refuses is a Failure naming it. inherits maps a before Python id that runs a method another class defines
    to that class's id of the method (py_listing's), so the run follows the method's rename."""
    inherits = inherits or {}
    latest = {i: i for i in before_ids}  # before id -> its id now, dropped ids included
    origin = {i: i for i in before_ids}  # each current id -> its before id
    removed: dict[str, str] = {}
    changed: set[str] = set()
    successors: dict[str, frozenset[str]] = {}
    literals: dict[str, list[tuple[str, str]]] = collections.defaultdict(list)
    for path, m in maps:
        current = set(origin)
        sources = {i: latest.get(inherits[o], inherits[o]) for i, o in origin.items() if o in inherits}
        renames, named = _stage_renames(m, current, sources)
        if msg := _stage_refusal(m, current, renames, named, before_rev):
            raise Failure(f"map {path}: {msg}")
        for i in [*(r.id for r in m.removed), *(c.id for c in m.changed), *(t for c in m.changed for t in c.into)]:
            canonical_id(i)
        origin = {renames.get(i, i): o for i, o in origin.items()}
        for i, o in origin.items():
            latest[o] = i
        changed = {renames.get(i, i) for i in changed}
        successors = {renames.get(k, k): frozenset(renames.get(s, s) for s in v) for k, v in successors.items()}
        for r in m.removed:
            removed[r.id] = r.what
            origin.pop(r.id, None)
        for c in m.changed:
            changed.add(c.id)
            if c.into:
                successors[c.id] = frozenset(c.into)
                if c.id not in c.into:
                    origin.pop(c.id, None)
        for c in m.changed:
            origin.setdefault(c.id, c.id)
        for lit in m.literals:
            for t in lit.test:
                literals[t].append((literal_contents(lit.from_), literal_contents(lit.to)))
    return IdMap(
        renamed={o: i for o, i in latest.items() if o != i},
        removed=removed,
        changed=frozenset(changed),
        successors=successors,
        literals={t: tuple(pairs) for t, pairs in literals.items()},
    )


def compare_ids(before: Sequence[str], after: Sequence[str], idmap: IdMap) -> tuple[list[str], list[str]]:
    """diff_ids of the mapped before ids and the after ids: each before id renamed, the removed ones dropped, a changed
    id with successors dropped unless it is one of them; every changed id is taken out of both results (a successor,
    a new test or a split's old id), successor_findings judging them."""
    mapped = [idmap.renamed.get(i, i) for i in before]
    mapped = [
        i for i in mapped if i not in idmap.removed and not (i in idmap.successors and i not in idmap.successors[i])
    ]
    removed, added = diff_ids(mapped, after)
    return [i for i in removed if i not in idmap.changed], [i for i in added if i not in idmap.changed]


def successor_findings(after: Sequence[str], idmap: IdMap) -> list[str]:
    """Each changed id's finding at the after side: a split's old id still present though into does not keep it, a
    successor missing, a changed id with no into (and no other entry's successor) missing."""
    present = set(after)
    succeeding = {s for v in idmap.successors.values() for s in v}
    lines: list[str] = []
    for x in sorted(idmap.changed):
        into = idmap.successors.get(x)
        if into is None:
            if x not in present and x not in succeeding:
                lines.append(f"testlist: changed {x} is missing")
            continue
        if x in present and x not in into:
            lines.append(f"testlist: changed {x} is still present; into does not keep it")
        lines += [f"testlist: changed {x}: successor {s} is missing" for s in sorted(into) if s not in present]
    return lines


# One run element: a test id and the path of a subtest under it ("" for the test itself). A Go path is go test's
# (TestX/a_b/c#01 after its top level); a Python path is unittest's _subDescription(), "[msg]", "(k=v)" or both.
Element = tuple[str, str]
_GO_ORDINAL = re.compile(r"(.*?)(#[0-9]+)?", re.DOTALL)


def go_run_elements(output: str) -> tuple[list[Element], list[str]]:
    """The elements of go test -json output, one per "run" event (its Test under its Package), and the tests that
    failed or were skipped; a line that is not an event (build output) is skipped."""
    elements: list[Element] = []
    failed: list[str] = []
    for line in output.splitlines():
        if not line.startswith("{"):
            continue
        try:
            event = json.loads(line)
        except ValueError as e:
            raise Failure(f"go test -json: not an event: {line!r}") from e
        test = event.get("Test")
        if not test:
            continue
        if event.get("Action") == "run":
            top, _, sub = test.partition("/")
            elements.append((f"go:{event['Package']}.{top}", sub))
        elif event.get("Action") in ("fail", "skip"):
            failed.append(f"go:{event['Package']}.{test}")
    return elements, failed


# Run in the worktree as `python3.15 -I -B -c PY_SUBTEST_PROGRAM <result-file> <dotted>...`: each module's tests run
# with a result that records every test at its start and every subtest, a passing one included (unittest calls
# addSubTest with outcome None), and the tests or subtests that failed. An expected failure that passes is both, as a
# subtest "(unexpected success)" of its own, a path no subTest can have: unittest counts the run as failed, and the test
# no longer reads like one that fails as expected. The result is a file, as for the listing. It also holds every random
# name tempfile drew in this process: tempfile's one generator is wrapped, so a name the tests spell themselves is never
# taken for a random one. A name a child process draws is _with_names' to find.
PY_SUBTEST_PROGRAM = """\
import json, os, sys, tempfile, unittest
sys.path.insert(0, os.getcwd())
ran, failed, drawn = [], [], set()
draw = tempfile._RandomNameSequence.__next__
def recorded(sequence):
    name = draw(sequence)
    drawn.add(name)
    return name
tempfile._RandomNameSequence.__next__ = recorded
class Result(unittest.TestResult):
    def startTest(self, test):
        super().startTest(test)
        ran.append([test.id(), ""])
    def addSubTest(self, test, subtest, outcome):
        super().addSubTest(test, subtest, outcome)
        ran.append([test.id(), subtest.id()])
        if outcome is not None:
            failed.append([test.id(), subtest.id()])
    def addFailure(self, test, err):
        super().addFailure(test, err)
        failed.append([test.id(), ""])
    def addError(self, test, err):
        super().addError(test, err)
        failed.append([test.id(), ""])
    def addSkip(self, test, reason):
        super().addSkip(test, reason)
        failed.append([test.id(), ""])
    def addUnexpectedSuccess(self, test):
        super().addUnexpectedSuccess(test)
        outcome = [test.id(), f"{test.id()} (unexpected success)"]
        ran.append(outcome)
        failed.append(outcome)
suite = unittest.TestSuite(unittest.defaultTestLoader.loadTestsFromName(name) for name in sys.argv[2:])
suite.run(Result())
with open(sys.argv[1] + ".tmp", "w", encoding="utf-8") as f:
    json.dump({"ran": ran, "failed": failed, "drawn": sorted(drawn)}, f)
os.rename(sys.argv[1] + ".tmp", sys.argv[1])
"""


RANDOM_NAME_CHARS = 8  # the length of every name tempfile draws; it puts a prefix before it and a suffix after it
SHORTEST_CHILD_NAME = 6  # the random part of a name mktemp makes is seldom shorter (its usual template is XXXXXX)
_RAND_MARK = re.compile(r"<rand[0-9]+>")


def unify_run_paths(text: str, drawn: Collection[str], worktree: str) -> str:
    """text with what differs between two runs of the same test replaced: each random name of the run (drawn) by
    <rand1>, <rand2> and so on, numbered in the order they first appear in text, so two names stay apart and one that
    comes again keeps its number, with the prefix, suffix and path around it kept; and the path of the worktree the
    tests ran in, as written or with its links resolved, by <worktree>. A name not in drawn stays, whatever it looks
    like."""
    for spelled in sorted({worktree, os.path.realpath(worktree)}, key=len, reverse=True):
        text = text.replace(spelled, "<worktree>")
    lengths = sorted({len(name) for name in drawn}, reverse=True)
    numbers: dict[str, int] = {}
    parts: list[str] = []
    start = k = 0
    while k < len(text):
        name = next((text[k : k + n] for n in lengths if text[k : k + n] in drawn), None)
        if name is None:
            k += 1
            continue
        parts += [text[start:k], f"<rand{numbers.setdefault(name, len(numbers) + 1)}>"]
        start = k = k + len(name)
    return "".join([*parts, text[start:]])


def _temporary_words(text: str) -> set[str]:
    """The words of SHORTEST_CHILD_NAME characters or more in text's paths under a directory for temporary files,
    text's known random names and worktree being unified (unify_run_paths)."""
    given = tempfile.gettempdir()
    roots = {given, os.path.realpath(given), "/tmp", os.path.realpath("/tmp")}
    below = "|".join(re.escape(root) for root in sorted(roots, key=len, reverse=True))
    paths = re.findall(rf"(?:{below})/([^'\"\s]*)", _RAND_MARK.sub("<>", text))
    return {w for path in paths for w in re.findall(r"\w+", path) if len(w) >= SHORTEST_CHILD_NAME}


def _child_name(word: str, source: str) -> str:
    """The random part of a word that only one run named: what tempfile draws after its own prefix or a prefix of
    the module's source that ends in "_", else the whole word. So a child's name whose prefix runs on in letters, or
    whose suffix starts in a word's character, hides that prefix or suffix."""
    prefix, name = word[:-RANDOM_NAME_CHARS], word[-RANDOM_NAME_CHARS:]
    known = prefix == tempfile.gettempprefix() or (prefix.endswith("_") and prefix in source)
    return name if known else word


def py_module_timeout_s(module: str) -> float:
    """The wall-clock cap of one Python test module's run: PY_RUN_BASE_S, and PY_DRIVER_MODULE_S when it is a proof
    driver (under gate/proofs/drivers), else PY_MODULE_S."""
    return PY_RUN_BASE_S + (PY_DRIVER_MODULE_S if module.startswith(PROOF_DRIVERS) else PY_MODULE_S)


@dataclasses.dataclass(frozen=True)
class Run:
    """One child process for run_at_once: its argv, working directory, environment and wall-clock cap, and whether it
    is heavy, a run that itself spreads over the machine's CPUs (a proof driver's nested gate runs)."""

    argv: list[str]
    cwd: str
    env: Mapping[str, str]
    timeout_s: float
    heavy: bool = False


def _signal_group(pgid: int, sig: int) -> None:
    with contextlib.suppress(ProcessLookupError, PermissionError):
        os.killpg(pgid, sig)


def _kill_groups(pgids: Collection[int]) -> None:
    """KILL to each group with SIGINT and SIGTERM held, so neither cuts it short; a stop held meanwhile is raised
    once the mask is restored."""
    held = signal.pthread_sigmask(signal.SIG_BLOCK, {signal.SIGINT, signal.SIGTERM})
    try:
        for pgid in pgids:
            _signal_group(pgid, signal.SIGKILL)
    finally:
        signal.pthread_sigmask(signal.SIG_SETMASK, held)


def _stop_all(procs: Collection[subprocess.Popen[bytes]], grace_s: float, now_ns: Callable[[], int]) -> None:
    """TERM to every group at once, one grace shared by all the leaders, then KILL to every group from a finally, so
    a second interrupt in the grace cannot skip it; each leader is reaped."""
    try:
        for proc in procs:
            _signal_group(proc.pid, signal.SIGTERM)
        deadline_ns = now_ns() + round(grace_s * 1e9)
        for proc in procs:
            with contextlib.suppress(subprocess.TimeoutExpired):
                proc.wait(timeout=max(deadline_ns - now_ns(), 0) / 1e9)
    finally:
        _kill_groups([proc.pid for proc in procs])
        for proc in procs:
            proc.wait()


def run_at_once(
    runs: Sequence[Run],
    at_once: int,
    settles: Callable[[int, gorun.Result], bool] = lambda k, result: False,
    *,
    heavy_at_once: int | None = None,
    grace_s: float = gorun.GRACE_S,
    now_ns: Callable[[], int] = time.monotonic_ns,
) -> list[gorun.Result | None]:
    """Each run's Result, as gorun.run gives it, with up to at_once of them running together, started in order; of the
    heavy runs, up to heavy_at_once (at_once when None) run together, and while one of them waits for another to end,
    the later runs that are not heavy start in its place.

    Every child starts in a session of its own, its output in files, stdin /dev/null; past its cap its group gets TERM,
    the grace, then KILL, and a group its leader left is killed when the leader ends. When settles(k, result) says
    run k decides the outcome, no later run starts and those running are stopped: their results are None. Everything
    runs in the calling thread, so a stop (TERM, an interrupt) raises here, and every running group is stopped before
    it goes on.
    """
    at_once = max(at_once, 1)
    heavy_at_once = at_once if heavy_at_once is None else max(heavy_at_once, 1)
    results: list[gorun.Result | None] = [None] * len(runs)
    live: dict[int, tuple[subprocess.Popen[bytes], int]] = {}
    waiting = list(range(len(runs)))  # the runs not started, in order
    last = len(runs)  # runs from here on never start
    with tempfile.TemporaryDirectory(prefix="testlist-runs-") as tmp:
        try:
            while live or any(k < last for k in waiting):
                for k in [k for k in waiting if k < last]:
                    if len(live) >= at_once:
                        break
                    if runs[k].heavy and sum(runs[i].heavy for i in live) >= heavy_at_once:
                        continue
                    with (
                        open(os.path.join(tmp, f"{k}.stdout"), "wb") as out,
                        open(os.path.join(tmp, f"{k}.stderr"), "wb") as err,
                        term.critical(),
                    ):  # a stop waits until the child is held in live
                        proc = term.popen(
                            list(runs[k].argv),
                            cwd=runs[k].cwd,
                            env=dict(runs[k].env),
                            stdin=subprocess.DEVNULL,
                            stdout=out,
                            stderr=err,
                        )
                        live[k] = (proc, now_ns() + round(runs[k].timeout_s * 1e9))
                    waiting.remove(k)
                oldest = min(live)
                with contextlib.suppress(subprocess.TimeoutExpired):
                    term.wait_for_exit(live[oldest][0], term.STOP_CHECK_SLICE_S, now_ns=now_ns)
                for j in sorted(live):
                    if j not in live:  # stopped by an earlier run that settled the outcome
                        continue
                    proc, deadline_ns = live[j]
                    timed_out = proc.poll() is None and now_ns() >= deadline_ns
                    if proc.returncode is None and not timed_out:
                        continue
                    if timed_out:
                        _stop_all([proc], grace_s, now_ns)
                    _kill_groups([proc.pid])  # a grandchild its leader left behind
                    del live[j]  # only once stopped: a stop meanwhile finds it in live
                    results[j] = gorun.Result(
                        exit=proc.returncode,
                        stdout=_read_text(os.path.join(tmp, f"{j}.stdout")),
                        stderr=_read_text(os.path.join(tmp, f"{j}.stderr")),
                        timed_out=timed_out,
                    )
                    if j < last and settles(j, results[j]):
                        last = j + 1
                        later = sorted(i for i in live if i > j)
                        _stop_all([live[i][0] for i in later], grace_s, now_ns)
                        for i in later:
                            del live[i]
        finally:
            _stop_all([proc for proc, _ in live.values()], grace_s, now_ns)
    return results


def _read_text(path: str) -> str:
    with open(path, "rb") as f:
        return f.read().decode("utf-8", errors="replace")


def py_run_elements(
    wt: str, modules: Sequence[str], rev: str, timeout_s: float | None = None, jobs: int | None = None
) -> tuple[list[Element], list[str]]:
    """The elements of a run of the Python test modules in wt, each module in a process of its own (PY_SUBTEST_PROGRAM),
    and each test or subtest that failed, errored, was skipped or passed though marked an expected failure. A subtest
    path's random names and worktree are unified (unify_run_paths): a test that puts a fresh temporary path into its
    subTest parameters names the same subtest at both sides, whichever process drew the path's name (_with_names).
    Each run of a module is bounded by timeout_s, py_module_timeout_s of it when None; a run it kills is a Failure
    naming the module.

    Up to jobs modules run at once (run_at_once), the gate's worker count (workers.parse) when None; the results are
    taken in the modules' order, so they and the Failure raised are those of a run of one module at a time: the first
    module, in order, whose run fails is the one named, and a module whose subtests name a word another process drew
    runs once more before any later module is judged."""
    at_once = workers.parse(os.environ) if jobs is None else jobs
    ran: list[Element] = []
    failed: list[Element] = []
    with tempfile.TemporaryDirectory(prefix="testlist-") as tmp:  # never in the worktree: git status would see it
        outs = [os.path.join(tmp, f"ran-{k}.json") for k in range(len(modules))]
        firsts = _py_module_runs(wt, list(zip(modules, outs, strict=True)), timeout_s, at_once)
        # Each module's first run, in order, up to the first that failed; the ones that need a second run take it
        # together, and only then is the failed one judged, as a run of one module at a time would reach it.
        datas: list[dict[str, list]] = []
        stopped: Failure | None = None
        for module, out, result in zip(modules, outs, firsts, strict=True):
            try:
                datas.append(_py_module_data(module, rev, out, result))
            except Failure as e:
                stopped = e
                break
        words = [_unexplained_words(wt, module, data) for module, data in zip(modules, datas, strict=False)]
        again_at = [k for k, (found, _) in enumerate(words) if found]
        agains = _py_module_runs(wt, [(modules[k], f"{outs[k]}.again") for k in again_at], timeout_s, at_once)
        second = dict(zip(again_at, agains, strict=True))
        for k, (module, data) in enumerate(zip(modules, datas, strict=False)):
            again = _py_module_data(module, rev, f"{outs[k]}.again", second[k]) if k in second else None
            tests_run, tests_failed, drawn = _with_names(data, again, *words[k])
            for found, tests in ((ran, tests_run), (failed, tests_failed)):
                found += [
                    (f"py:{test}", unify_run_paths(py_sub_path(test, sub), drawn, wt) if sub else "")
                    for test, sub in tests
                ]
        if stopped is not None:
            raise stopped
    return ran, [f"{test}/{sub}" if sub else test for test, sub in failed]


def _py_module_runs(
    wt: str, runs: Sequence[tuple[str, str]], timeout_s: float | None, at_once: int
) -> list[gorun.Result | None]:
    """The Result of a run of each (module, result file) pair, PY_SUBTEST_PROGRAM writing to the file, up to at_once
    at a time; a run killed by its cap or that wrote no result settles the outcome (run_at_once).

    A proof driver runs whole nested gate runs, each of which spreads over the CPUs, so the drivers share the at_once
    workers as the gate's scheduler shares a run's workers among the rows that run side by side (workers.split): about
    the square root of at_once drivers run together, each given its share as VORSAR_CEP_WORKERS, as a row of the gate
    is given its own (env.row_env), and the other modules fill the rest of the pool. A driver's worlds hide that
    setting from their nested runs (gate/proofs/drivers/support.py), as they do under the gate's proofs rows, so what
    bounds those runs here is how many drivers run together: fewer than a proofs row, which runs at_once of them."""
    env = {**os.environ, "PWD": wt}
    drivers_at_once, share = workers.split(at_once, sum(module.startswith(PROOF_DRIVERS) for module, _ in runs))
    driver_env = {**env, workers.NAME: str(share)}
    return run_at_once(
        [
            Run(
                argv=[mutate.PYTHON, "-I", "-B", "-c", PY_SUBTEST_PROGRAM, out, module],
                cwd=wt,
                env=driver_env if module.startswith(PROOF_DRIVERS) else env,
                timeout_s=py_module_timeout_s(module) if timeout_s is None else timeout_s,
                heavy=module.startswith(PROOF_DRIVERS),
            )
            for module, out in runs
        ],
        at_once,
        lambda k, result: result.timed_out or not os.path.exists(runs[k][1]),
        heavy_at_once=drivers_at_once,
    )


def _py_module_data(module: str, rev: str, out: str, result: gorun.Result | None) -> dict[str, list]:
    """The result PY_SUBTEST_PROGRAM wrote to out for one test module; a run killed by its cap, or that wrote none, is
    a Failure naming the module. A run never started (None) stands only after a run that settled the outcome."""
    if result is None:
        raise Failure(f"the Python subtest run of {module} at {rev} did not start")
    if result.timed_out or not os.path.exists(out):
        raise Failure(f"the Python subtest run of {module} at {rev}: exit {result.exit}: {_first_output_line(result)}")
    with open(out, "rb") as f:
        return json.loads(f.read().decode("utf-8", errors="replace"))


def _unexplained_words(wt: str, module: str, data: Mapping[str, list]) -> tuple[set[str], str]:
    """The words of the run's subtest temporary paths that neither the run drew nor the module's source holds, and
    that source. A run that failed explains none of them: it is taken as it is."""
    drawn = frozenset(data["drawn"])
    with open(os.path.join(wt, *module.split(".")) + ".py", "rb") as f:
        source = f.read().decode("utf-8", errors="replace")
    if data["failed"]:
        return set(), source
    paths = (unify_run_paths(sub, drawn, wt) for _, sub in data["ran"] if sub)
    return {w for path in paths for w in _temporary_words(path) if w not in source}, source


def _with_names(
    data: Mapping[str, list], again: Mapping[str, list] | None, words: Collection[str], source: str
) -> tuple[list[list[str]], list[list[str]], frozenset[str]]:
    """What ran and what failed in a run of one test module, as PY_SUBTEST_PROGRAM writes both, and the run's random
    names. Those the test process drew it recorded. One drawn by another process (a Python child, the mktemp command)
    is known by what it is, a name that the same code does not give again: when a subtest's temporary path holds a word
    that the module's source does not (_unexplained_words), the module runs once more (again), and a word the second
    run does not name is random. When the second run fails, or runs other tests or subtests, it explains no word; its
    failures are the module's."""
    ran, failed, drawn = data["ran"], data["failed"], frozenset(data["drawn"])
    if again is None:
        return ran, failed, drawn
    if again["failed"] or [test for test, _ in again["ran"]] != [test for test, _ in ran]:
        return ran, again["failed"], drawn
    named = "\n".join(sub for _, sub in again["ran"])
    return ran, failed, drawn | {_child_name(w, source) for w in words if w not in named}


def py_sub_path(test_id: str, subtest_id: str) -> str:
    """A Python subtest's path: the text after "<test id> " in its id(), verbatim."""
    prefix = test_id + " "
    if not subtest_id.startswith(prefix):
        raise Failure(f"subtest {subtest_id!r} is not under {test_id}")
    return subtest_id.removeprefix(prefix)


def _param_call(sub: str) -> tuple[int, ast.Call] | None:
    """A Python subtest path's parameter group (unittest's "(k=<repr>, ...)", after any "[msg] ") parsed as the
    keywords of a call to f, with the index in sub where the group starts; None when the path has no group whose
    every value is a Python expression on one line (a "(<subtest>)", or an object's repr such as "<X at 0x...>")."""
    starts = [0] if sub.startswith("(") else [i + 2 for i in range(len(sub)) if sub.startswith("] (", i)]
    for start in starts:
        try:
            call = ast.parse("f" + sub[start:], mode="eval").body
        except SyntaxError, ValueError:
            continue
        if (
            isinstance(call, ast.Call)
            and isinstance(call.func, ast.Name)
            and not call.args
            and all(k.arg and k.value.lineno == k.value.end_lineno == 1 for k in call.keywords)
        ):
            return start, call
    return None


def _renamed_value(value: str, idmap: IdMap) -> str | None:
    """A parameter value that is a renamed or moved test's id (go: or py:), or a Python one's id without its "py:",
    as the new id in the same spelling; None otherwise."""
    if value in idmap.renamed:
        return idmap.renamed[value]
    if (to := idmap.renamed.get(f"py:{value}")) is not None:
        return to.removeprefix("py:")
    return None


def _renamed_params(sub: str, idmap: IdMap) -> str:
    """A Python subtest path with each string parameter that names a renamed or moved test spelled as the after side
    spells it, so a subtest that only follows the map reads the same at both sides: a value holding the test's id
    (_renamed_value) takes the new id; a Go test name with another value of the same parameters naming its package
    (a directory, as gate/timing.json's pkg, or an import path) takes the new name, and that value the new package
    in its own spelling, when the map renamed or moved that test of that package. Every other parameter stays."""
    if not idmap.renamed or (found := _param_call(sub)) is None:
        return sub
    start, call = found
    values = [k.value for k in call.keywords if isinstance(k.value, ast.Constant) and isinstance(k.value.value, str)]
    new: dict[int, str] = {}  # index in values -> its new text
    for i, node in enumerate(values):
        if (to := _renamed_value(node.value, idmap)) is not None:
            new[i] = to
    for i, pkg in enumerate(values):
        given = pkg.value
        path = given if given == GO_MODULE or given.startswith(f"{GO_MODULE}/") else _go_import_path(given)
        for j, name in enumerate(values):
            if i == j or not _go_test_name(name.value):
                continue
            to = idmap.renamed.get(f"go:{path}.{name.value}")
            if to is None:
                continue
            new_path, _, new_name = to.removeprefix("go:").rpartition(".")
            new.setdefault(j, new_name)
            new.setdefault(i, new_path if path == given else _go_directory(new_path))
    if not new:
        return sub
    source = ("f" + sub[start:]).encode("utf-8")  # ast's columns are UTF-8 byte offsets
    for i in sorted(new, key=lambda i: values[i].col_offset, reverse=True):
        node = values[i]
        source = source[: node.col_offset] + repr(new[i]).encode("utf-8") + source[node.end_col_offset :]
    return sub[:start] + source.decode("utf-8")[1:]


def _names_removed(sub: str, idmap: IdMap) -> bool:
    """Whether a Python subtest path's parameters name a test the map removes, so the subtest may go with it: a string
    value equal to the removed test's id (go: or py:), or to a Python one's id without its "py:"; or a Go test name with
    another value of the same parameters naming its package (a directory, as gate/timing.json's pkg, or an import
    path), when the map removed that test of that package. Values are compared whole, never as part of other text; a
    path whose parameters do not read as one call (_param_call) names nothing."""
    if not idmap.removed or (found := _param_call(sub)) is None:
        return False
    values = [k.value.value for k in found[1].keywords if isinstance(k.value, ast.Constant)]
    texts = [v for v in values if isinstance(v, str)]
    if any(v in idmap.removed or f"py:{v}" in idmap.removed for v in texts):
        return True
    for i, given in enumerate(texts):
        package = given if given == GO_MODULE or given.startswith(f"{GO_MODULE}/") else _go_import_path(given)
        for j, name in enumerate(texts):
            if i != j and _go_test_name(name) and f"go:{package}.{name}" in idmap.removed:
                return True
    return False


def _relabelled(sub: str, pairs: Sequence[tuple[str, str]]) -> str:
    """A Python subtest path with each [msg] and k=<repr> naming a pair's from taking its to, in one pass: a text one
    pair gives is never another's from."""
    spelled = {form(old): form(new) for old, new in reversed(pairs) for form in ("[{}]".format, "={!r}".format)}
    longest_first = sorted(spelled, key=len, reverse=True)
    return re.sub("|".join(map(re.escape, longest_first)), lambda m: spelled[m[0]], sub) if spelled else sub


def _mapped_sub(test: str, mapped: str, sub: str, idmap: IdMap) -> str:
    """A subtest path with the test's subtest literals (K3s pairs) applied: a run of Go levels equal to go test's
    spelling of a pair's from (a from holding "/" spans as many levels as go test splits it into), any #NN on its
    last level kept, takes its to's; of two pairs that match, the one spanning more levels, whatever the order the
    map lists them in. A Python [msg] or k=<repr> naming a from takes its to (_relabelled), once its parameters
    naming a renamed or moved test have taken its new name (_renamed_params)."""
    pairs = idmap.literals.get(test) or idmap.literals.get(mapped) or ()
    if not sub:
        return sub
    if test.startswith("py:"):
        return _relabelled(_renamed_params(sub, idmap), pairs)
    spans = [(mutate.go_rewrite(old).split("/"), new) for old, new in pairs]
    spans.sort(key=lambda pair: len(pair[0]), reverse=True)
    levels = sub.split("/")
    out: list[str] = []
    i = 0
    while i < len(levels):
        for span, new in spans:
            last = i + len(span) - 1
            if last >= len(levels) or levels[i:last] != span[:-1]:
                continue
            m = _GO_ORDINAL.fullmatch(levels[last])
            assert m is not None
            if m[1] == span[-1]:
                out.append(mutate.go_rewrite(new) + (m[2] or ""))
                i = last + 1
                break
        else:
            out.append(levels[i])
            i += 1
    return "/".join(out)


def _groups_of(idmap: IdMap) -> dict[str, str]:
    """Each changed id's split group, named by its least id: an id with its successors, a merge's olds with their
    common successor, a plain changed id alone."""
    parent = {i: i for i in idmap.changed}

    def root(i: str) -> str:
        while parent[i] != i:
            i = parent[i]
        return i

    for x, into in sorted(idmap.successors.items()):
        for s in sorted(into):
            parent.setdefault(s, s)
            a, b = sorted((root(x), root(s)))
            parent[b] = a
    return {i: root(i) for i in parent}


def subtest_lines(before: Sequence[Element], after: Sequence[Element], idmap: IdMap) -> tuple[list[str], list[str]]:
    """The subtest verdict: the mapped before subtests (removed tests' dropped) against the after ones outside the
    changed tests, each difference a "-" or "+" line (exit 1), save a lost Python subtest whose parameters name a test
    the map removes (_names_removed), which goes with that test; within each split group of changed tests, the sub
    paths of its old tests against those of its successors, a "lost" or "gained" line each (printed, exit 0). A lost
    subtest is shown by the name it had before; a "-" line adds the name the map makes of it, when that is another.
    The tests themselves are the id comparison's."""
    groups = _groups_of(idmap)
    had: dict[Element, list[Element]] = collections.defaultdict(list)  # a name after the map -> the names before it
    for t, sub in sorted(before):
        if sub and t not in idmap.removed:
            to = idmap.renamed.get(t, t)
            had[to, _mapped_sub(t, to, sub, idmap)].append((t, sub))
    plain_b = collections.Counter({e: len(names) for e, names in had.items() if e[0] not in groups})
    plain_a = collections.Counter(e for e in after if e[1] and e[0] not in groups)
    differences: list[str] = []
    for e, n in sorted((plain_b - plain_a).items()):
        if e[0].startswith("py:") and _names_removed(e[1], idmap):
            continue  # a data-driven subtest keyed by a test the map removes goes with that test
        for name in had[e][:n]:
            made = "" if name == e else f" (the map makes it {e[0]}/{e[1]})"
            differences.append(f"testlist: - {name[0]}/{name[1]}{made}")
    differences += [f"testlist: + {t}/{sub}" for t, sub in sorted((plain_a - plain_b).elements())]
    printed: list[str] = []
    for group in sorted(set(groups.values())):
        old = sorted((e, name) for e, names in had.items() if groups.get(e[0]) == group for name in names)
        new = sorted((e, e) for e in after if e[1] and groups.get(e[0]) == group)
        b, a = (collections.Counter(sub for (_, sub), _ in side) for side in (old, new))
        for side, word, count in ((old, "lost", b - a), (new, "gained", a - b)):
            for (_, sub), name in side:
                if count[sub] > 0:
                    count[sub] -= 1
                    printed.append(f"testlist: {word} {name[0]}/{name[1]}")
    return differences, printed


@dataclasses.dataclass(frozen=True)
class Spelling:
    """A text that can still select an old test in a tracked file. kind "word": the text with no [A-Za-z0-9_] on
    either side, a hit counting only in a file that also spells near (a directory) when near is set; "moved": a word
    whose hit counts only where the same JSON object or array, or else the same line, also spells near; "subtest": a
    Go test and its subtest as go test names them, bounded as a word; "dotted": a dotted Python name not preceded by
    [A-Za-z0-9_.] and not followed by [A-Za-z0-9_]; "path": a repository path or base name as written, near as for
    "word"."""

    text: str
    kind: str
    near: str | None = None


# A go: id, its subtest path included: the shortest import path before a test name that ends the id or a "/".
_GO_ID = re.compile(r"go:(github\.com/vorsar/cep(?:/[^/]*?)*?)\.([A-Za-z_][A-Za-z0-9_]*)(?:/(.*))?", re.DOTALL)


def _go_directory(import_path: str) -> str:
    return "." if import_path == GO_MODULE else import_path.removeprefix(GO_MODULE + "/")


def _go_id_parts(test_id: str) -> tuple[str, str, str | None]:
    m = _GO_ID.fullmatch(test_id)
    if m is None:
        raise Failure(f"not a test id: {test_id}")
    return m[1], m[2], m[3]


def selector_spellings(
    old: str, new: Collection[str], before_ids: Collection[str], after_ids: Collection[str]
) -> list[Spelling]:
    """The spellings by which a tracked file may still select the old test (renamed, moved, removed, or a changed id
    absent after; new holds its new ids, none for a removal). Go: the name as a word, near its directory when another
    package has a test of that name before; a moved test's name near its old directory; a subtest (an old id with a
    subtest path) as go test names it. Python: the coarsest name the commit empties, read from after_ids: the module
    (dotted, and as its path), else the class, else the method's id, with the method's name as a word when no other
    test before has it."""
    if old.startswith("py:"):
        return _py_spellings(old, before_ids, after_ids)
    path, name, sub = _go_id_parts(old)
    if sub is not None:
        return [Spelling(f"{name}/{mutate.go_rewrite(sub)}", "subtest")]
    moved = [_go_id_parts(n) for n in new if n.startswith("go:")]
    if moved and all(n_name == name and n_path != path for n_path, n_name, _ in moved):
        return [Spelling(name, "moved", _go_directory(path))]
    shared = any(i.startswith("go:") and _go_id_parts(i)[1] == name and _go_id_parts(i)[0] != path for i in before_ids)
    return [Spelling(name, "word", _go_directory(path) if shared else None)]


def _py_spellings(old: str, before_ids: Collection[str], after_ids: Collection[str]) -> list[Spelling]:
    body = old.removeprefix("py:")
    module, cls, method = body.rsplit(".", 2)
    after = [i.removeprefix("py:") for i in after_ids if i.startswith("py:")]
    if not any(i.startswith(module + ".") for i in after):
        return [Spelling(module, "dotted"), Spelling(module.replace(".", "/") + ".py", "path")]
    if not any(i.startswith(f"{module}.{cls}.") for i in after):
        return [Spelling(f"{module}.{cls}", "dotted")]
    spellings = [Spelling(body, "dotted")]
    if not any(i.startswith("py:") and i != old and i.rpartition(".")[2] == method for i in before_ids):
        spellings.append(Spelling(method, "word"))
    return spellings


def map_spellings(m: rename_map.RenameMap) -> list[tuple[str, Spelling]]:
    """The spellings a map makes stale that no test id carries, each with what it named: a reshape's deleted file
    (in from and not in to), as its repository path and as its base name near its directory; and each name a
    Python test move moves or copies, under its old module."""
    out: list[tuple[str, Spelling]] = []
    for r in m.reshapes:
        for name in r.from_:
            if name not in r.to:
                path = name if r.dir == "." else f"{r.dir}/{name}"
                out += [(path, Spelling(path, "path")), (path, Spelling(name, "path", r.dir))]
    for mv in m.moves:
        if rename_map.is_py_module(mv.from_) and rename_map.is_test_module(mv.to):
            for name in [*mv.decls, *(c.from_.partition(":")[2] for c in mv.copies)]:
                dotted = f"{mv.from_}.{name}"
                out.append((dotted, Spelling(dotted, "dotted")))
    return out


def expand_entries(
    timing: str, nets: str, ids: Collection[str], subtests: Mapping[str, Collection[str]]
) -> dict[str, frozenset[str]]:
    """What each coarse entry selects at one side, by key: timing:py:<id> every listed Python id equal to it or
    under it; timing:go:<dir>.<test> the Go test; nets:<net id> a Go net's test, or with a subtest the elements under
    <test>/<subtest> in go test's spelling (subtests: each test's sub paths), and a Python net's method."""
    listed = set(ids)
    out: dict[str, frozenset[str]] = {}
    table = json.loads(timing)
    for e in table.get("go", []):
        out[f"timing:go:{e['pkg']}.{e['test']}"] = frozenset({f"go:{_go_import_path(e['pkg'])}.{e['test']}"} & listed)
    for e in table.get("py", []):
        under = f"py:{e['id']}"
        out[f"timing:py:{e['id']}"] = frozenset(i for i in listed if i == under or i.startswith(under + "."))
    for net in json.loads(nets).get("nets", []):
        if "py" in net:
            out[f"nets:{net['id']}"] = frozenset({f"py:{net['py']}"} & listed)
        elif "test" in net:
            test = f"go:{_go_import_path(net.get('pkg', '.'))}.{net['test']}"
            if "subtest" not in net:
                out[f"nets:{net['id']}"] = frozenset({test} & listed)
                continue
            sub = "/".join(mutate.go_rewrite(level) for level in net["subtest"].split("/"))
            out[f"nets:{net['id']}"] = frozenset(
                f"{test}/{s}" for s in subtests.get(test, ()) if s == sub or s.startswith(sub + "/")
            )
    return out


def _mapped_set(selected: Collection[str], idmap: IdMap) -> set[str]:
    """Ids mapped through the id map: renamed, removed ones dropped, a changed id with successors replaced by all of
    them."""
    out: set[str] = set()
    for i in selected:
        if i in idmap.removed:
            continue
        j = idmap.renamed.get(i, i)
        out |= idmap.successors.get(j, frozenset({j}))
    return out


def _mapped_timing_key(key: str, selected: Collection[str], idmap: IdMap) -> str:
    """The after entry's key for a before timing entry: a Go test's renamed or moved id; a Python id whose every
    selected test moved under one new name (module, class or method level); else the key itself."""
    if key.startswith("timing:go:"):
        dir_name = key.removeprefix("timing:go:")
        directory, _, name = dir_name.rpartition(".")
        renamed = idmap.renamed.get(f"go:{_go_import_path(directory)}.{name}")
        if renamed is None:
            return key
        path, new_name, _ = _go_id_parts(renamed)
        return f"timing:go:{_go_directory(path)}.{new_name}"
    entry = "py:" + key.removeprefix("timing:py:")
    if not selected or any(idmap.renamed.get(i, i) == i for i in selected):
        return key
    names = set()
    for i in selected:
        suffix, new = i.removeprefix(entry), idmap.renamed[i]
        names.add(new.removesuffix(suffix) if new.endswith(suffix) else "")
    return f"timing:py:{names.pop().removeprefix('py:')}" if len(names) == 1 and "" not in names else key


def timing_findings(
    before: Mapping[str, frozenset[str]], after: Mapping[str, frozenset[str]], idmap: IdMap
) -> list[str]:
    """gate/timing.json's rule: each before entry has its after entry (by the mapped id), and every test its before
    set maps to (each changed id with successors replaced by all of them, removed ids dropped) is selected by some
    after entry; a lost test is named, one line each. An entry whose every before test the maps remove (removed tests
    and inherited runs) may go with them; one still naming a kept or renamed test is named when it has no after
    entry."""
    selected = set().union(*(v for k, v in after.items() if k.startswith("timing:")))
    lines: list[str] = []
    for key in sorted(k for k in before if k.startswith("timing:")):
        shown = key.split(":", 2)[2]
        if _mapped_timing_key(key, before[key], idmap) not in after:
            if before[key] and all(i in idmap.removed for i in before[key]):
                continue
            lines.append(f"testlist: gate/timing.json {shown}: no entry after; its tests lose the stress row")
            continue
        mapped = _mapped_set(before[key], idmap)
        lost = sorted(mapped - selected)
        n = len(mapped) - len(lost)
        lines += [
            f"testlist: gate/timing.json {shown}: selects {n} tests after, not the {len(mapped)} mapped from before: "
            f"- {i}"
            for i in lost
        ]
    return lines


def _element_candidates(element: str, idmap: IdMap) -> list[str]:
    """What a before element (a test id, or a Go test and subtest path) may be after the map: its renamed or moved
    id, or each successor of a changed one, with its subtest's literals applied; none for a removed test."""
    sub: str | None = None
    top = element
    if element.startswith("go:"):
        path, name, sub = _go_id_parts(element)
        top = f"go:{path}.{name}"
    if top in idmap.removed:
        return []
    mapped = idmap.renamed.get(top, top)
    tops = sorted(idmap.successors.get(mapped, frozenset({mapped})))
    if sub is None:
        return tops
    return [f"{t}/{_mapped_sub(top, mapped, sub, idmap)}" for t in tops]


def nets_findings(before: Mapping[str, frozenset[str]], after_present: Collection[str], idmap: IdMap) -> list[str]:
    """gate/nets.json's rule, from the before side only: every element a before net selects, mapped, exists after
    (any successor of a split's old id will do)."""
    present = set(after_present)
    lines: list[str] = []
    for key in sorted(k for k in before if k.startswith("nets:")):
        for element in sorted(before[key]):
            if not any(c in present for c in _element_candidates(element, idmap)):
                net = key.removeprefix("nets:")
                lines.append(f"testlist: gate/nets.json {net}: {element} selects no test after the map")
    return lines


def mapped_verdict(
    removed: Sequence[str], added: Sequence[str], findings: Sequence[str], go_n: int = 0, py_n: int = 0
) -> tuple[int, list[str]]:
    """comparison_verdict of a mapped comparison, with the changed tests' findings after the id lines."""
    code, lines = comparison_verdict(removed, added, go_n, py_n)
    if not findings:
        return code, lines
    return 1, [*(lines if code else []), *findings]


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
    return py_listing(wt, py_test_modules(wt, rev), rev)[0]


def py_test_modules(wt: str, rev: str) -> list[str]:
    """The dotted names of the tracked gate/**/test_*.py modules in `wt`, sorted."""
    listed = gorun.run(["git", "ls-files", "-z", "--", "gate"], cwd=wt, timeout_s=GIT_TIMEOUT_S)
    if listed.exit != 0 or listed.timed_out:
        raise Failure(f"git ls-files at {rev}: exit {listed.exit}: {_first_output_line(listed)}")
    paths = sorted(
        p for p in listed.stdout.split("\0") if p.endswith(".py") and p.rsplit("/", 1)[-1].startswith("test_")
    )
    return [p.removesuffix(".py").replace("/", ".") for p in paths]


def py_listing(wt: str, modules: Sequence[str], rev: str) -> tuple[list[str], dict[str, str]]:
    """The Python test ids of the modules in `wt` (PY_LISTING_PROGRAM), and each inherited run's id onto the id of
    the method it runs, under the class that defines it."""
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
    return [f"py:{i}" for i in data["ids"]], {f"py:{k}": f"py:{v}" for k, v in data["inherits"].items()}


def ids_at_revision(trees: mutate.Worktrees, rev: str) -> tuple[list[str], list[str], dict[str, str]]:
    """The Go and the Python ids at `rev`, and py_listing's inherited runs; an empty list of either is a Failure."""
    wt = trees.at(rev, ())
    go = go_ids(wt, rev)
    py, inherits = py_listing(wt, py_test_modules(wt, rev), rev)
    for name, ids in (("Go", go), ("Python", py)):
        if not ids:
            raise Failure(f"no {name} tests at {rev}")
    return go, py, inherits


def map_at(rev: str, path: str) -> rename_map.RenameMap:
    """The rename map at path in rev, loaded; a map the loader refuses is a Failure with its message."""
    shown = gorun.run(["git", "show", f"{rev}:{path}"], cwd=os.getcwd(), timeout_s=GIT_TIMEOUT_S)
    if shown.exit != 0 or shown.timed_out:
        raise Failure(f"map {path}: git show at {rev}: exit {shown.exit}: {_first_output_line(shown)}")
    try:
        return rename_map.load_map(path, shown.stdout.encode("utf-8"))
    except rename_map.MapError as e:
        raise Failure(str(e)) from e


def _go_test_dir(path: str) -> str | None:
    """The directory of a _test.go path ("." at the root); None for any other path."""
    if not path.endswith("_test.go"):
        return None
    return path.rpartition("/")[0] or "."


def go_run_dirs(changed: Sequence[str], idmap: IdMap) -> list[str]:
    """The Go package directories whose tests run at both sides: each one holding a _test.go file the commit
    changes, and each mapped test's package (renamed or moved from and to, removed, changed), sorted."""
    dirs = {d for d in map(_go_test_dir, changed) if d is not None}
    mapped = [*idmap.renamed.items()]
    ids = [*(i for pair in mapped for i in pair), *idmap.removed, *idmap.changed]
    dirs |= {_go_directory(_go_id_parts(i)[0]) for i in ids if i.startswith("go:")}
    return sorted(dirs)


def _imports_of(module: str, text: str) -> set[str]:
    """The dotted names a module's import statements name: each imported module, and for a from-import its base and
    each base.name (a relative import resolved against the module's package)."""
    try:
        tree = ast.parse(text)
    except SyntaxError:
        return set()
    names: set[str] = set()
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            names |= {a.name for a in node.names}
        elif isinstance(node, ast.ImportFrom):
            parts = module.split(".")[: -node.level] if node.level else []
            base = ".".join([*parts, *([node.module] if node.module else [])])
            names |= {base, *(f"{base}.{a.name}" for a in node.names)}
    return names


def py_importers(sources: Mapping[str, str], changed: Collection[str]) -> set[str]:
    """The changed modules and every module that imports one of them, directly or through other modules."""
    importers: dict[str, set[str]] = collections.defaultdict(set)
    for module, text in sources.items():
        for name in _imports_of(module, text):
            if name in sources:
                importers[name].add(module)
    reached, todo = set(changed), list(changed)
    while todo:
        for module in importers[todo.pop()]:
            if module not in reached:
                reached.add(module)
                todo.append(module)
    return reached


def ensure_passed(output: str, rev: str) -> None:
    """A Failure naming the first test go test -json's output shows failing or skipped, with its first output line
    that is not go test's own (=== or --- lines); nothing when every test passed."""
    _, failed = go_run_elements(output)
    if not failed:
        return
    first = sorted(failed)[0]
    line = ""
    for raw in output.splitlines():
        if not raw.startswith("{"):
            continue
        event = json.loads(raw)
        text = str(event.get("Output", "")).strip()
        if (
            event.get("Action") == "output"
            and f"go:{event.get('Package')}.{event.get('Test')}" == first
            and text
            and not text.startswith(("=== ", "--- "))
        ):
            line = text
            break
    raise Failure(f"{first} did not pass at {rev}: {line}")


def unit_timeout_s(registry: str) -> int:
    """gate/registry.json's unit row's timeout_s, the bound of each package's go test run."""
    for row in json.loads(registry).get("rows", []):
        if row.get("id") == "unit":
            return int(row["timeout_s"])
    raise Failure("gate/registry.json has no unit row")


def _changed_paths(before: str, after: str) -> list[str]:
    diff = gorun.run(["git", "diff", "--name-only", "-z", before, after], cwd=os.getcwd(), timeout_s=GIT_TIMEOUT_S)
    if diff.exit != 0 or diff.timed_out:
        raise Failure(f"git diff {before} {after}: exit {diff.exit}: {_first_output_line(diff)}")
    return [p for p in diff.stdout.split("\0") if p]


def _go_module_and_pattern(directory: str) -> tuple[str, str]:
    """A Go package directory's module (of GO_MODULE_DIRS), and the package as a go command run in it names it."""
    if directory == "gate/proofs" or directory.startswith("gate/proofs/"):
        rel = directory.removeprefix("gate/proofs").lstrip("/")
        return "gate/proofs", f"./{rel}" if rel else "."
    return ".", directory if directory == "." else f"./{directory}"


def go_elements_at(wt: str, rev: str, dirs: Sequence[str], go_ids: Collection[str]) -> list[Element]:
    """The elements of a go test -json run of each directory whose package has tests at this side, bounded by the
    unit row's timeout; a test that fails or is skipped is a Failure."""
    with open(os.path.join(wt, "gate", "registry.json"), "rb") as f:
        timeout = unit_timeout_s(f.read().decode("utf-8", errors="replace"))
    packages = {_go_id_parts(i)[0] for i in go_ids}
    elements: list[Element] = []
    for d in dirs:
        if _go_import_path(d) not in packages:
            continue
        module, pattern = _go_module_and_pattern(d)
        argv = ["go", *(["-C", module] if module != "." else []), "test", "-json", "-count=1", f"-timeout={timeout}s"]
        result = gorun.run(
            [*argv, pattern],
            cwd=wt,
            env={**os.environ, **env.PINNED, "PWD": wt},
            timeout_s=timeout + 60,
        )
        if result.timed_out:
            raise Failure(f"go test of {d} at {rev}: killed by the wall clock")
        ensure_passed(result.stdout, rev)
        if result.exit != 0:
            raise Failure(f"go test of {d} at {rev}: exit {result.exit}: {_first_output_line(result)}")
        elements += go_run_elements(result.stdout)[0]
    return elements


def ensure_order_free(wt: str, rev: str, side: str, dirs: Sequence[str], go_ids: Collection[str]) -> None:
    """A Failure naming the side when a test of a package in dirs does not pass alone, or a package in dirs with test
    files there does not pass shuffled with one of testorder's seeds, or a run leaves the tree other than it was, or the
    build leaves out a test file of one of dirs. Its details name every such run, with the command that repeats it in a
    checkout of rev and the end of its output."""
    present = {_go_id_parts(i)[0] for i in go_ids}
    patterns: dict[str, list[str]] = {}
    runs_none: list[tuple[str, str]] = []
    for d in dirs:
        module, pattern = _go_module_and_pattern(d)
        if _go_import_path(d) in present:
            patterns.setdefault(module, []).append(pattern)
        elif os.path.isdir(os.path.join(wt, d)):
            runs_none.append((module, pattern))
    go_env = {**os.environ, **env.PINNED}
    with tempfile.TemporaryDirectory(prefix="testlist-") as tmp:  # never in the worktree: git status would see it
        try:
            packages = [
                p for module in patterns for p in testorder.list_packages(wt, module, patterns[module], go_env, tmp)
            ]
            # A directory whose package runs no test at this side is listed too, so that a test file the go tool
            # builds there, one holding only a TestMain, is not judged left out. A directory go cannot load builds
            # none of its test files, so it stays unlisted and each of them is judged left out.
            for module, pattern in runs_none:
                with contextlib.suppress(testorder.ListFailed):
                    packages += testorder.list_packages(wt, module, [pattern], go_env, tmp)
            report = testorder.check(
                packages,
                root=wt,
                env=go_env,
                out_dir=tmp,
                at_once=workers.parse(os.environ),
                directories=dirs,
            )
        except testorder.ListFailed as e:
            raise Failure(f"{e}, at the {side} revision {rev}") from e
    if report.findings:
        first, *rest = report.findings
        more = f" (and {len(rest)} more above)" if rest else ""
        raise Failure(
            f"{first.what}{more}, at the {side} revision {rev}", [x for f in report.findings for x in f.details()]
        )


# A module that calls one of these lists a directory, so it reads files it never names.
_LISTS_A_DIRECTORY = ("walk(", "listdir(", "scandir(", "glob(", "iterdir(", "ls-files", "ls-tree")
# What stands on either side of a path's part inside a string: a quote or a path separator.
_PART_EDGE = r"[\"'/\\]"


def _named_in_a_string(name: str) -> re.Pattern[str]:
    """name as a whole part of a path inside a string: a quote or a path separator on each side."""
    return re.compile(_PART_EDGE + re.escape(name) + _PART_EDGE)


def py_readers(sources: Mapping[str, str], data: Mapping[str, str], changed: Collection[str]) -> set[str]:
    """The modules of sources (dotted name onto text) that may read one of the changed files as data: each that names,
    inside a string, the file's name or its directory's (a path joined from parts, a name built at run time under a
    named directory), and each that lists directories and names, inside a string, a directory on the file's path. A
    changed file that one of the gate's data files names (data: path onto text) counts as that data file too, since
    what reads a data file reads the files it names: gate/law.json lists the files the law row reads."""
    paths, todo = set(changed), list(changed)
    while todo:
        named = _named_in_a_string(todo.pop())
        for d in sorted(data.keys() - paths):
            if named.search(data[d]):
                paths.add(d)
                todo.append(d)
    lists = {m for m, text in sources.items() if any(call in text for call in _LISTS_A_DIRECTORY)}
    readers: set[str] = set()
    for p in sorted(paths):
        *dirs, base = p.split("/")
        near = [_named_in_a_string(n) for n in (base, *dirs[-1:])]
        far = [_named_in_a_string(n) for n in dirs]
        for module, text in sources.items():
            if any(n.search(text) for n in near) or (module in lists and any(n.search(text) for n in far)):
                readers.add(module)
    return readers


def py_elements_at(
    wt: str, rev: str, changed: Sequence[str], idmap: IdMap, py_ids: Collection[str], jobs: int | None = None
) -> list[Element]:
    """The elements of a run of each Python test module at this side that the commit changes, that imports a changed
    module directly or through others, that holds a mapped test, or that may read a changed file (py_readers) or
    imports a module that may, up to jobs at once (py_run_elements); a failed test is a Failure."""
    listed = gorun.run(["git", "ls-files", "-z", "--", "*.py", "gate/*.json"], cwd=wt, timeout_s=GIT_TIMEOUT_S)
    if listed.exit != 0 or listed.timed_out:
        raise Failure(f"git ls-files at {rev}: exit {listed.exit}: {_first_output_line(listed)}")
    sources, data = {}, {}
    for path in (p for p in listed.stdout.split("\0") if p):
        with open(os.path.join(wt, path), "rb") as f:
            text = f.read().decode("utf-8", errors="replace")
        if path.endswith(".py"):
            sources[path.removesuffix(".py").replace("/", ".")] = text
        elif path.count("/") == 1:  # the gate's own data files, gate/<name>.json
            data[path] = text
    mapped = [*(i for pair in idmap.renamed.items() for i in pair), *idmap.removed, *idmap.changed]
    starts = {p.removesuffix(".py").replace("/", ".") for p in changed if p.endswith(".py")}
    starts |= {i.removeprefix("py:").rsplit(".", 2)[0] for i in mapped if i.startswith("py:")}
    tests = {i.removeprefix("py:").rsplit(".", 2)[0] for i in py_ids}
    reach = (starts & sources.keys()) | py_readers(sources, data, changed)
    modules = sorted(py_importers(sources, reach) | starts & tests)
    modules = [m for m in modules if m in tests]
    if not modules:
        return []
    elements, failed = py_run_elements(wt, modules, rev, jobs=jobs)
    if failed:
        raise Failure(f"{sorted(failed)[0]} did not pass at {rev}")
    return elements


def compare_revisions(
    before: str, after: str, maps: Sequence[str] = (), subtests: bool = True, jobs: int | None = None
) -> tuple[int, list[str]]:
    loaded = [(path, map_at(after, path)) for path in maps]
    changed = _changed_paths(before, after) if maps and subtests else []
    with mutate.Worktrees() as trees:
        go_b, py_b, inherits = ids_at_revision(trees, before)
        go_a, py_a, _ = ids_at_revision(trees, after)
        if not maps:
            removed, added = diff_ids([*go_b, *py_b], [*go_a, *py_a])
            return comparison_verdict(removed, added, len(go_a), len(py_a))
        idmap = id_map_of(loaded, [*go_b, *py_b], before_rev=before, inherits=inherits)
        removed, added = compare_ids([*go_b, *py_b], [*go_a, *py_a], idmap)
        code, lines = mapped_verdict(removed, added, successor_findings([*go_a, *py_a], idmap), len(go_a), len(py_a))
        if not subtests:
            return code, lines
        dirs = go_run_dirs(changed, idmap)
        sides = []
        coarse = []
        for side, rev, go, py in (("before", before, go_b, py_b), ("after", after, go_a, py_a)):
            wt = trees.at(rev, ())
            elements = go_elements_at(wt, rev, dirs, go)
            # Clean again: a file that run left would be there for every test of the order runs.
            ensure_order_free(trees.at(rev, ()), rev, side, dirs, go)
            elements += py_elements_at(wt, rev, changed, idmap, py, jobs)
            sides.append(elements)
            subs: dict[str, list[str]] = collections.defaultdict(list)
            for t, sub in elements:
                if sub:
                    subs[t].append(sub)
            coarse.append(expand_entries(_tracked_text(wt, TIMING), _tracked_text(wt, NETS), [*go, *py], subs))
    differences, printed = subtest_lines(sides[0], sides[1], idmap)
    after_present = [*go_a, *py_a, *(f"{t}/{sub}" for t, sub in sides[1] if sub)]
    differences += timing_findings(coarse[0], coarse[1], idmap) + nets_findings(coarse[0], after_present, idmap)
    if differences:
        return 1, [*(lines if code else []), *differences, *printed]
    return code, [*lines, *printed]


TIMING, NETS = "gate/timing.json", "gate/nets.json"


def _tracked_text(wt: str, path: str) -> str:
    """A JSON file of the worktree, or an empty object when the revision has none."""
    try:
        with open(os.path.join(wt, path), "rb") as f:
            return f.read().decode("utf-8", errors="replace")
    except FileNotFoundError:
        return "{}"


USAGE = "usage: testlist.py <before-rev> <after-rev> [--map <map.json>]... [--no-subtests] [--jobs <1-512>]"


def parse_args(argv: Sequence[str]) -> tuple[str, str, list[str], bool, int | None]:
    """The before and after revisions, the maps in order, whether subtests run and how many Python test modules run
    at once (--jobs, None for the gate's worker count); a Failure naming the usage. --jobs takes what
    VORSAR_CEP_WORKERS takes, a decimal from 1 to 512."""
    revs: list[str] = []
    maps: list[str] = []
    subtests = True
    jobs = None
    args = list(argv)
    while args:
        arg = args.pop(0)
        if arg == "--map" and args:
            maps.append(args.pop(0))
        elif arg == "--no-subtests":
            subtests = False
        elif arg == "--jobs" and args:
            try:
                jobs = workers.parse({workers.NAME: args.pop(0)})
            except workers.WorkersError as e:
                raise Failure(USAGE) from e
        elif arg.startswith("-"):
            raise Failure(USAGE)
        else:
            revs.append(arg)
    if len(revs) != 2:
        raise Failure(USAGE)
    return revs[0], revs[1], maps, subtests, jobs


def main(argv: Sequence[str]) -> int:
    signal.signal(signal.SIGCHLD, signal.SIG_DFL)
    term.install()
    try:
        before, after, maps, subtests, jobs = parse_args(argv)
        code, lines = compare_revisions(before, after, maps, subtests, jobs)
    except (Failure, mutate.Internal) as e:
        code, lines = 2, [*getattr(e, "details", ()), f"testlist: {e}"]
    except BaseException as e:  # every other failure, a stop included, is exit 2 with its reason
        print(f"testlist: internal error: {type(e).__name__}: {e}", flush=True)
        raise SystemExit(2) from e
    for line in lines:
        print(line, flush=True)
    return code


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
