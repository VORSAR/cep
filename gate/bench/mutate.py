"""One mutation, its one designated test, and a tracked file never written.

    python3.15 -I -B gate/bench/mutate.py (--file <path> --find <text> --replace <text> | --patch <diff file>) \\
        (--test <TopLevelTestName> [--subtest <path>] [--pkg <dir>] [--race] [--cpu <list>] | --py <unittest id>) \\
        [--timeout 120s] [--repeat N --load]
    python3.15 -I -B gate/bench/mutate.py --batch <mutations.json> [--timeout 120s] [--race] [--cpu <list>]
    python3.15 -I -B gate/bench/mutate.py --expect <entries.json> [--timeout 120s] [--race] [--cpu <list>]

Run from the repo's top level. A mutation is a find text replaced once in one file (it must occur exactly once), or
a unified diff (`git diff`'s output included; a batch entry's "patch" holds the diff's text), split on the newline
alone: each hunk is placed by its old lines occurring exactly once as whole lines of the progressively patched file
(at its start or right after a newline), its start lines ignored and its line counts checked; a new, deleted or
renamed file, a quoted path and the no-newline marker are refused. Every file it names must be tracked and equal to
HEAD.

Every run, Go and --py alike, in every mode (single, --batch, --repeat N --load, --race, --cpu, --expect), is in the
run's one detached worktree per revision, outside the repo, reset between entries: the plant is committed there,
hooks off, under a throwaway identity: one way of running for every mode. So an uncommitted or untracked file
never reaches a run, `head:` names the tree tested, a test reading a data file at run time reads the plant, and a
test calling git sees a clean tree. A worktree is removed when the run ends, a stop included; one of this run's
worktrees still listed or on disk after that is exit 2.

The designated test is --test, a top-level Go Test run in the first file's package or in --pkg's (a guard test of a
package's contract may live in a package that imports it), or --py, a dotted unittest id. --subtest (batch key
"subtest") names one subtest of --test: split at "/", each level rewritten as go test names it (each Go space to
"_"), QuoteMeta'd and anchored, so F3 never runs F30; a probe run first, each level also allowing go test's #NN
suffix for a repeated name (two digits or more, so a sibling named `case#1` is another test), must count exactly one
run, and each run at the subtest's depth is printed as `ran:`. Go
runs `go test -json` in the worktree, never with -trimpath, and under --race every go command of the run (the
compiled check's go list and go test) has CGO_ENABLED=1, as the gate's race row does, while without --race the
environment's CGO_ENABLED passes through; a --py id runs as `python3.15 -I -B -X dev -W error
<worktree>/gate/runner/pyshim.py <worktree> <id> <report>` from the worktree, with --timeout as its wall clock.

A batch entry holds the single-mode flags as keys (file, find, replace, patch, test, subtest, py, pkg; a leading
"./" in pkg is dropped), with note, an optional id, and timeout: a Go duration or positive seconds (written as a Go
duration, no exponent), replacing --timeout for that entry. An --expect
entry also needs id (unique), old_rev and new_rev (full commit ids of this repository) and expect ({"old":
<outcome>, "new": <outcome>}); old_test, new_test, old_subtest, new_subtest, old_py and new_py name a side's own
test, and "control": true with no mutation reads the real code. Each entry runs at each revision, the plant built
on that revision's blob; the mutation must occur exactly once in each, and the header prints each side's plant under
`plant at old <rev>:` and `plant at new <rev>:` when the two differ. It prints `entry <id> <side> <rev>:
<outcome> (expected <word>)` for each side, then `expect: <n> entries, <k> as expected; differing: <ids or none>`,
and exits 0 only when nothing differs.

Refused (exit 2) before any go or Python test command: a file not tracked or differing from HEAD, a find text or a
hunk occurring other than exactly once, a malformed diff (a hunk line without its newline, CRLF line endings), a plant
that changes nothing (find equals replace, a hunk whose old and new lines are the same, hunks that cancel out), a
--file that is not a regular file, a timeout time.ParseDuration
would not read as one nanosecond to its longest (about 2562047h) or a number that is not finite, an id that is not
one printable token, a note holding a control character or a line break, a subtest with a --cpu list of more than
one value (go test runs it once per value), a --pkg that is not a tracked directory, a test name that
is not a top-level Test identifier, a --subtest without --test, with an empty level or with a rune go test would
escape, a --py id that is not dotted identifiers, a mutation or a test given both ways or neither, --subtest,
--pkg, --race or --cpu with --py, a malformed batch (every entry is checked before the first build), and a .go plant
in a file the Go test's build does not compile at the revision planted (`<file> is not compiled by ./<pkg>'s test
build`): the files compiled are the GoFiles and CgoFiles of each package `go list -deps -test -json ./<pkg>` (with
-race under --race) lists inside the tree, and the TestGoFiles and XTestGoFiles of the package named. A plant in any
other file is applied in the worktree, where the test reads it: data, JSON, and a .go file the go tool never
compiles because a component of its path is named testdata or starts with "_" or ".".

Go outcomes, judged in order from go test -json's events (test2json's actions come from go test's framed result
lines; output text never decides a verdict, since a t.Log continuation can look like a result line at any depth):
timeout (go test's own -timeout: an output event starting `panic: test timed out after` from a test that ran and
never ended, and the package's fail), invalid when the designated test or subtest has no run action or a skip, red
on its fail action (a parent's fail alone is invalid), green on exit 0, its pass action and no test's fail, invalid
otherwise, as when the probe's run events of the designated path number other than one. Python outcomes: timeout
(the wall clock), red (exit 1, the shim's only problem `failed: 1 failures, 0 errors`, and unittest's last `Ran N
tests in` line saying 1), green (exit 0 and `passed 1 tests`), invalid (anything else: an import error, a skip,
zero tests, a failure beside a leak). Only red counts. Single mode exits 0 on
red, 1 otherwise; batch mode 0 when every entry is red; --repeat N --load runs N times under CPU hogs and exits 0
when k >= 1 of N. Exit 2 on a refusal or an internal error; the last line says which.

Known limits: a literal sibling named like go test's repeat suffix (`x#01` beside `x`) makes the probe count 2, so
it reads invalid (go test names both alike; invalid is the safe answer). A test that writes go's 0x16 framing byte,
or forges unittest's last `Ran` line after its summary, is a deliberately hostile test: the residue class of
ADR-0015 §3.6.
"""

import argparse
import dataclasses
import decimal
import difflib
import json
import math
import os
import re
import shutil
import signal
import sys
import tempfile
import unicodedata
from collections.abc import Callable, Mapping, Sequence
from typing import NoReturn

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))

from gate import term
from gate.bench import gorun
from gate.runner import jsonstream, rows, stress

WALL_EXTRA_S = 120.0
LOOKUP_TIMEOUT_S = 60.0
LIST_TIMEOUT_S = 120.0
TAIL = 20
OUTCOMES = ("red", "green", "timeout", "invalid")
PYTHON = "python3.15"  # the pytests row's interpreter (gate/runner/rows/pytests.py PYTHON)
TRIPLE = frozenset({"file", "find", "replace"})
MUTATION_KEYS = TRIPLE | {"patch"}
TARGET_KEYS = frozenset({"test", "subtest", "py"})
PLAIN_KEYS = MUTATION_KEYS | TARGET_KEYS | {"id", "note", "pkg", "timeout"}
SIDE_KEYS = frozenset(f"{side}_{key}" for side in ("old", "new") for key in TARGET_KEYS)
EXPECT_KEYS = PLAIN_KEYS | SIDE_KEYS | {"old_rev", "new_rev", "expect", "control"}
EXPECT_REQUIRED = ("id", "old_rev", "new_rev", "expect")
FULL_REV = re.compile(r"[0-9a-f]{40}")
THROWAWAY = {
    "GIT_AUTHOR_NAME": "mutate.py",
    "GIT_AUTHOR_EMAIL": "mutate@invalid",
    "GIT_COMMITTER_NAME": "mutate.py",
    "GIT_COMMITTER_EMAIL": "mutate@invalid",
}
NO_HOOKS = ("-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false")
GO_META = frozenset("\\.+*?()|[]{}^$")  # regexp.QuoteMeta's set
# unicode.IsSpace, which go test's name rewriting uses (testing/match.go isSpace): each becomes "_".
GO_SPACES = frozenset(
    map(
        chr,
        (
            0x09,
            0x0A,
            0x0B,
            0x0C,
            0x0D,
            0x20,
            0x85,
            0xA0,
            0x1680,
            *range(0x2000, 0x200B),
            0x2028,
            0x2029,
            0x202F,
            0x205F,
            0x3000,
        ),
    )
)
_DURATION = re.compile(r"(?:[0-9]+(?:\.[0-9]*)?(?:ns|us|µs|ms|s|m|h))+")
_UNIT_NS = {"ns": 1, "us": 10**3, "µs": 10**3, "ms": 10**6, "s": 10**9, "m": 60 * 10**9, "h": 3600 * 10**9}
GO_LONGEST_NS = 2**63 - 1  # time.Duration's largest value, about 2562047.788h: time.ParseDuration refuses more
BREAKS = frozenset({"Cc", "Zl", "Zp"})  # control characters and line or paragraph separators: they can break a line
_HUNK = re.compile(r"^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@")
_SKIP = ("diff --git ", "index ", "old mode ", "new mode ")
_UNSUPPORTED = (
    "new file mode ",
    "deleted file mode ",
    "rename from ",
    "rename to ",
    "similarity index ",
    "copy from ",
    "copy to ",
    "Binary files ",
    "GIT binary patch",
    "\\ No newline",
)


class Refused(Exception):
    """Exit 2 before any go or Python test command."""


class Stale(Refused):
    """A refusal that names a net gone stale: its file, find text, hunk, package or build no longer holds the plant.
    main() prints it as any refusal (exit 2, `error: refused: <message>`); gate/bench/nets.py reads it as a verdict."""


class Dirty(Refused):
    """A refusal that names a file differing from HEAD: the working tree, not the net, is at fault.
    main() prints it as any refusal; gate/bench/nets.py refuses the whole judge run with it."""


class Internal(Exception):
    """Exit 2: a git step of the run failed, or one of the run's worktrees outlived it."""


class Helped(Exception):
    """--help printed the usage: exit 0."""


class _Parser(argparse.ArgumentParser):
    def error(self, message: str) -> NoReturn:
        raise Refused(f"usage: {message}")

    def exit(self, status: int = 0, message: str | None = None) -> NoReturn:
        """Reached only from --help, after the usage is printed (error is overridden above)."""
        raise Helped


@dataclasses.dataclass(frozen=True)
class Target:
    test: str = ""  # a Go top-level Test ("" in the Python mode)
    levels: tuple[str, ...] = ()  # the Go subtest path, each level rewritten as go test names it
    py: str = ""  # a unittest id ("" in the Go mode)

    @property
    def full(self) -> str:
        return "/".join((self.test, *self.levels))


@dataclasses.dataclass(frozen=True)
class Change:
    file: str
    original: str
    mutant: str


@dataclasses.dataclass(frozen=True)
class Entry:
    id: str
    changes: tuple[Change, ...]  # the plant at HEAD (plain and single mode) or at new_rev (--expect); () for a control
    old: Target  # plain and single mode: old == new
    new: Target
    pkg: str  # the Go package directory; "" for Python
    note: str
    timeout: str  # a Go duration: the entry's "timeout", else the run's --timeout
    old_rev: str = ""
    new_rev: str = ""
    expect: tuple[str, str] = ("", "")
    control: bool = False
    old_changes: tuple[Change, ...] = ()  # --expect: the plant applied to old_rev's blobs

    @property
    def target(self) -> Target:
        """Plain and single mode's one target."""
        return self.new


def seconds(duration: str, key: str = "--timeout") -> float:
    """A Go duration (`120s`, `2m30s`, `500ms`) in seconds; refused, naming `key`, unless time.ParseDuration reads it
    as at least a nanosecond (it truncates less to 0, which go test reads as no timeout) and at most its longest."""
    if not _DURATION.fullmatch(duration):
        raise Refused(f"{key} {duration!r} is not a Go duration")
    ns = _go_ns(duration)
    if ns is not None and ns < 1:
        raise Refused(f"{key} {duration!r} is not positive")
    if ns is None or ns > GO_LONGEST_NS:
        raise Refused(f"{key} {duration!r} is longer than Go's longest duration, about 2562047h")
    return ns / 10**9


def _go_ns(duration: str) -> int | None:
    """time.ParseDuration's nanoseconds for a duration _DURATION matches, step for step as go1.27.4's time/format.go
    computes them: each part's integer times its unit, plus its fraction in float64 truncated to whole nanoseconds
    (so 0.5ns0.5ns is 0, as the pinned go returns); None where Go reports an overflow."""
    total = 0
    for whole, fraction, unit in re.findall(r"([0-9]+)(?:\.([0-9]*))?(ns|us|µs|ms|s|m|h)", duration):
        v = 0
        for c in whole:  # leadingInt
            if v > (1 << 63) // 10:
                return None
            v = v * 10 + int(c)
            if v > 1 << 63:
                return None
        f, scale, overflow = 0, 1.0, False
        for c in fraction:  # leadingFraction: digits past the precision are dropped
            if overflow or f > ((1 << 63) - 1) // 10 or f * 10 + int(c) > 1 << 63:
                overflow = True
                continue
            f, scale = f * 10 + int(c), scale * 10
        u = _UNIT_NS[unit]
        if v > (1 << 63) // u:
            return None
        v *= u
        if f > 0:
            v += int(float(f) * (float(u) / scale))
            if v > 1 << 63:
                return None
        total += v
        if total > 1 << 63:
            return None
    return total


def _git(*argv: str, env: Mapping[str, str] | None = None) -> gorun.Result:
    merged = None if env is None else {**os.environ, **env}
    return gorun.run(["git", *argv], cwd=os.getcwd(), env=merged, timeout_s=LOOKUP_TIMEOUT_S)


def _git_ok(*argv: str, env: Mapping[str, str] | None = None) -> gorun.Result:
    result = _git(*argv, env=env)
    if result.exit != 0:
        first = (result.stderr.strip().splitlines() or [""])[0]
        raise Internal(f"git {' '.join(argv)}: exit {result.exit}: {first}")
    return result


def _occurrences(text: str, find: str) -> int:
    """Overlapping occurrences: `aa` occurs twice in `aaa`."""
    count, at = 0, text.find(find)
    while at != -1:
        count += 1
        at = text.find(find, at + 1)
    return count


def go_rewrite(level: str) -> str:
    """One subtest level as go test names it: each Go space becomes "_"."""
    return "".join("_" if c in GO_SPACES else c for c in level)


def quote_meta(text: str) -> str:
    """regexp.QuoteMeta."""
    return "".join("\\" + c if c in GO_META else c for c in text)


def target(test: str | None, subtest: str | None, py: str | None) -> Target:
    """The designated test: exactly one of a top-level Go Test (with a subtest path, split at "/") and a dotted
    unittest id. A level holding a rune that is neither a Go space nor printable is refused: go test would escape it
    with strconv.QuoteRune, which is not emulated."""
    if test is not None and py is not None:
        raise Refused("the designated test is test or py: not both")
    if py is not None:
        if subtest is not None:
            raise Refused("subtest names a Go subtest: not with py")
        parts = py.split(".")
        if len(parts) < 2 or not all(part.isidentifier() for part in parts):
            raise Refused(f"py {py!r} is not a dotted unittest id")
        return Target(py=py)
    if test is None:
        raise Refused("the designated test is test or py: neither is given")
    if not test.isidentifier() or not test.startswith("Test"):
        raise Refused(f"--test {test!r} is not a top-level Test identifier")
    if subtest is None:
        return Target(test=test)
    levels = subtest.split("/")
    if "" in levels:
        raise Refused(f"--subtest {subtest!r} has an empty level")
    for level in levels:
        if any(c not in GO_SPACES and not c.isprintable() for c in level):
            raise Refused(f"--subtest {subtest!r} holds a rune go test would escape")
    return Target(test, tuple(go_rewrite(level) for level in levels))


def pattern(t: Target, probe: bool) -> str:
    """go test's -run for the target: each level QuoteMeta'd and anchored; the probe also lets each level carry the
    #NN suffix go test gives a repeated name."""
    parts = [f"^{t.test}$"]
    for level in t.levels:
        parts.append(f"^{quote_meta(level)}{'(#[0-9]{2,})?' if probe else ''}$")
    return "/".join(parts)


def events(stdout: str) -> list[dict[str, object]]:
    """go test -json's events, in order; a line that is not a JSON object with an Action is no event."""
    found = []
    for line in stdout.splitlines():
        try:
            event = json.loads(line)
        except ValueError:
            continue
        if isinstance(event, dict) and isinstance(event.get("Action"), str):
            found.append(event)
    return found


def _started(evs: Sequence[Mapping[str, object]]) -> list[str]:
    return [str(e.get("Test")) for e in evs if e.get("Action") == "run" and e.get("Test")]


def runs(evs: Sequence[Mapping[str, object]], t: Target) -> list[str]:
    """The probe's count: the run events of the designated path, each level allowing a `#NN` suffix."""
    rx = re.escape(t.test) + "".join("/" + re.escape(level) + r"(?:#[0-9]{2,})?" for level in t.levels)
    return [name for name in _started(evs) if re.fullmatch(rx, name)]


def ran(evs: Sequence[Mapping[str, object]], t: Target) -> list[str]:
    """Every run event under the designated parent at the designated depth, whatever its last level: a run that
    selected a sibling (F30 beside F3) shows it here."""
    parent = re.escape(t.test) + "".join("/" + re.escape(level) + r"(?:#[0-9]{2,})?" for level in t.levels[:-1])
    return [name for name in _started(evs) if re.fullmatch(parent + r"/[^/]+", name)]


def parse_patch(text: str) -> list[tuple[str, list[tuple[str, str]]]]:
    """A unified diff (git diff's output included) as [(path, [(old block, new block), ...])]. Hunk start lines are
    ignored: each hunk is placed by its old block occurring exactly once; its counts must match its body."""
    if "\r\n" in text:
        raise Refused("--patch: CRLF line endings: a patch's lines end in LF alone (a path would keep its CR)")
    files: list[tuple[str, list[tuple[str, str]]]] = []
    lines = _lines(text)
    i = 0
    while i < len(lines):
        line = lines[i]
        if line.startswith(_SKIP):
            i += 1
        elif line.startswith(_UNSUPPORTED):
            raise Refused(f"--patch: {line.strip()!r} is not supported: a plant edits existing files in place")
        elif line.startswith("--- "):
            if i + 1 >= len(lines) or not lines[i + 1].startswith("+++ "):
                raise Refused("--patch: a --- line without its +++ line")
            files.append((_patch_path(line[4:], lines[i + 1][4:]), []))
            i += 2
        elif m := _HUNK.match(line):
            if not files:
                raise Refused("--patch: a hunk before any file header")
            old, new, i = _hunk(lines, i + 1, int(m[1] or 1), int(m[2] or 1))
            files[-1][1].append((old, new))
        elif line.strip():
            raise Refused(f"--patch: unexpected line {line.rstrip()!r}")
        else:
            i += 1
    if not files or any(not hunks for _, hunks in files):
        raise Refused("--patch: no file with a hunk")
    return files


def _lines(text: str) -> list[str]:
    """The text's lines, each keeping its newline, split on the newline alone: str.splitlines also splits on form
    feed, FS, GS, RS, NEL, U+2028 and U+2029, which a context line may hold. A last line without its newline is kept
    as it is."""
    parts = text.split("\n")
    return [part + "\n" for part in parts[:-1]] + ([parts[-1]] if parts[-1] else [])


def _patch_path(old: str, new: str) -> str:
    old, new = old.rstrip("\n").split("\t")[0], new.rstrip("\n").split("\t")[0]
    if old.startswith('"') or new.startswith('"'):
        raise Refused("--patch: a quoted path is not supported")
    if "/dev/null" in (old, new):
        raise Refused("--patch: a plant edits existing files in place")
    if old.startswith("a/") and new.startswith("b/"):
        old, new = old[2:], new[2:]
    if old != new:
        raise Refused(f"--patch: --- {old} and +++ {new} name different files")
    if not old or os.path.isabs(old) or ".." in old.split("/"):
        raise Refused(f"--patch: {old!r} is not a repo-relative path")
    return old


def _hunk(lines: list[str], i: int, old_n: int, new_n: int) -> tuple[str, str, int]:
    old: list[str] = []
    new: list[str] = []
    while len(old) < old_n or len(new) < new_n:
        if i >= len(lines):
            raise Refused("--patch: a hunk shorter than its header")
        line = lines[i]
        if not line.endswith("\n"):
            raise Refused("--patch: a hunk line without its newline: git apply calls the patch corrupt")
        tag, body = (" ", line) if line == "\n" else (line[0], line[1:])  # an editor may strip a blank context line
        if tag == " ":
            old.append(body)
            new.append(body)
        elif tag == "-":
            old.append(body)
        elif tag == "+":
            new.append(body)
        else:
            raise Refused(f"--patch: a hunk line starting {tag!r}")
        i += 1
    if len(old) != old_n or len(new) != new_n:
        raise Refused("--patch: a hunk's lines do not match its header")
    if not old:
        raise Refused("--patch: a hunk with no old line cannot be placed")
    return "".join(old), "".join(new), i


def _whole_lines(text: str, block: str) -> list[int]:
    """Where `block` (whole lines, each ending in a newline) occurs as whole lines of `text`: at offset 0 or right
    after a newline. Overlapping occurrences each count."""
    found, at = [], text.find(block)
    while at != -1:
        if at == 0 or text[at - 1] == "\n":
            found.append(at)
        at = text.find(block, at + 1)
    return found


def apply(path: str, original: str, hunks: Sequence[tuple[str, str]]) -> str:
    """The hunks applied in order on the progressively mutated text, each occurring exactly once as whole lines."""
    text = original
    for old, new in hunks:
        found = _whole_lines(text, old)
        if len(found) != 1:
            raise Stale(f"a hunk of {path} occurs {len(found)} times, not exactly once")
        text = text[: found[0]] + new + text[found[0] + len(old) :]
    return text


def base_text(path: str, rev: str | None = None, label: str = "") -> str:
    """A repo-relative file's text: at HEAD, refused unless it is a tracked regular file equal to HEAD; or at `rev`,
    refused unless it exists there as a blob (a directory names a tree). `label` names it in the refusal."""
    named = label or path
    if rev is not None:
        if _git("cat-file", "-e", f"{rev}:{path}").exit != 0:
            raise Stale(f"{path} does not exist at {rev[:12]}")
        if _git("cat-file", "-t", f"{rev}:{path}").stdout.strip() != "blob":
            raise Stale(f"{named} is not a regular file")
        return _git_ok("show", f"{rev}:{path}").stdout
    if _git("ls-files", "--error-unmatch", "--", path).exit != 0:
        raise Stale(f"{path} is not tracked")
    if not os.path.isfile(path):
        raise Stale(f"{named} is not a regular file")
    if _git("diff", "--quiet", "HEAD", "--", path).exit != 0:
        raise Dirty(f"{path} differs from HEAD")
    with open(path, "rb") as f:
        return f.read().decode("utf-8", errors="surrogateescape")


def changes_of(spec: Mapping[str, object], rev: str | None = None) -> tuple[Change, ...]:
    """The mutation's changed files, on HEAD's file or `rev`'s blob: one from file, find and replace, or one per path
    of the patch, the hunks of a path named in several ---/+++ pairs merged in order. changes_from's rule, read through
    base_text at `rev`."""
    return changes_from(spec, lambda path, label: base_text(path, rev, label))


def changes_from(spec: Mapping[str, object], read: Callable[[str, str], str]) -> tuple[Change, ...]:
    """The mutation's changed files, each read through `read`: one pure rule for both halves (the nightly reads files
    at HEAD, the PR check reads the working tree). It runs no git and opens no file of its own; every path check, the
    empty find, find == replace, hunk merging across ---/+++ pairs, and the equal and cancelling hunks live here.
    `read(path, label)` returns the file's text, or raises Stale (gone, untracked, not a regular file) or Refused;
    `label` names the file in a refusal, as base_text's does: "" for a patch path, "--file X" for a find. The reader
    takes the label as well as the path, so the "is not a regular file" refusal stays
    byte-identical for both forms."""
    if "patch" in spec:
        hunks: dict[str, list[tuple[str, str]]] = {}
        for path, found in parse_patch(str(spec["patch"])):
            hunks.setdefault(path, []).extend(found)
        changes = []
        for path, found in hunks.items():
            if any(old == new for old, new in found):
                raise Refused(f"a plant that changes nothing: a hunk of {path} has the same old and new lines")
            original = read(path, "")
            mutant = apply(path, original, found)
            if mutant == original:
                raise Refused(f"a plant that changes nothing: {path}'s hunks cancel out")
            changes.append(Change(path, original, mutant))
        return tuple(changes)
    file, find = str(spec["file"]), str(spec["find"])
    if not file or os.path.isabs(file) or ".." in file.split("/"):
        raise Refused(f"--file {file!r} is not a repo-relative path")
    if not find:
        raise Refused("--find is empty")
    if find == str(spec["replace"]):
        raise Refused("a plant that changes nothing: find equals replace")
    original = read(file, f"--file {file}")
    count = _occurrences(original, find)
    if count != 1:
        raise Stale(f"--find occurs {count} times in {file}, not exactly once")
    return (Change(file, original, original.replace(find, str(spec["replace"]), 1)),)


def _entry_timeout(value: object, default: str) -> str:
    """An entry's "timeout": a Go duration string, or positive seconds, written as a Go duration with no exponent;
    the run's --timeout when absent. Either is refused, naming the batch key, unless go test can read it."""
    if value is None:
        return default
    if isinstance(value, str):
        seconds(value, "timeout")
        return value
    number = isinstance(value, int | float) and not isinstance(value, bool)
    if number and (isinstance(value, int) or math.isfinite(value)) and value > 0:
        duration = format(decimal.Decimal(repr(value)), "f") + "s"
        seconds(duration, "timeout")
        return duration
    raise Refused(f"timeout {value!r} is not a Go duration or positive seconds")


def _side(spec: Mapping[str, object], side: str) -> Target:
    """One side's designated test: each of test, subtest and py from `<side>_<key>` if present, else `<key>`."""
    keys = ("test", "subtest", "py")
    found = [spec.get(f"{side}_{key}", spec.get(key)) for key in keys]
    return target(*(None if value is None else str(value) for value in found))


def _rev(spec: Mapping[str, object], key: str) -> str:
    """A full commit id naming a commit of this repository."""
    rev = str(spec[key])
    if not FULL_REV.fullmatch(rev):
        raise Refused(f"{key} {rev!r} is not a full commit id")
    if _git("rev-parse", "--verify", "--quiet", f"{rev}^{{commit}}").stdout.strip() != rev:
        raise Refused(f"{key} {rev} names no commit")
    return rev


def entry(spec: Mapping[str, object], timeout: str, expect: bool = False) -> Entry:
    """Every refusal of one mutation and its designated tests, before any go or Python test command: one mutation
    form (none for a control), one target per side, all Go or all Python, pkg with Go only; with --expect, an id,
    two revisions that exist and the outcome expected at each, the mutation exact-once at both."""
    keys = set(spec)
    control = spec.get("control") is True
    if control:
        if keys & MUTATION_KEYS:
            raise Refused(f"a control entry has no mutation: {sorted(keys & MUTATION_KEYS)}")
    elif "patch" in keys and keys & TRIPLE:
        raise Refused("the mutation is file, find and replace, or patch: not both")
    elif "patch" not in keys and TRIPLE - keys:
        raise Refused(f"the mutation is file, find and replace, or patch: missing {', '.join(sorted(TRIPLE - keys))}")
    old, new = _side(spec, "old"), _side(spec, "new")
    if bool(old.py) != bool(new.py):
        raise Refused("an entry is all Go or all Python")
    if new.py and spec.get("pkg") is not None:
        raise Refused("pkg names a Go package: not with py")
    pkg = None if spec.get("pkg") is None else pkg_of(spec)
    if pkg is not None:
        if not pkg or os.path.isabs(pkg) or ".." in pkg.split("/"):
            raise Refused(f"--pkg {pkg!r} is not a repo-relative directory")
        if not os.path.isdir(pkg) or not _git("ls-files", "--", pkg).stdout.strip():
            raise Stale(f"--pkg {pkg!r} is not a directory holding tracked files")
    extra: dict[str, object] = {}
    if expect:
        missing = [key for key in EXPECT_REQUIRED if key not in keys]
        if missing:
            raise Refused(f"an --expect entry needs id, old_rev, new_rev and expect: missing {', '.join(missing)}")
        old_rev, new_rev = _rev(spec, "old_rev"), _rev(spec, "new_rev")
        words = spec["expect"]
        assert isinstance(words, dict)  # read_batch checked its shape
        changes = () if control else changes_of(spec, new_rev)
        extra = {
            "old_rev": old_rev,
            "new_rev": new_rev,
            "expect": (words["old"], words["new"]),
            "control": control,
            "old_changes": () if control else changes_of(spec, old_rev),
        }
    else:
        changes = changes_of(spec)
    if new.py:
        pkg = ""
    elif pkg is None:
        if not changes:
            raise Refused("a Go control entry names its pkg")
        pkg = pkg_of(spec)
    note, ident = str(spec.get("note", "")), str(spec.get("id", ""))
    return Entry(ident, changes, old, new, pkg, note, timeout, **extra)


def _value_types(spec: Mapping[str, object]) -> None:
    """expect: exactly an old and a new outcome word; control: the literal true; timeout: checked by
    _entry_timeout; every other value a string: an id one printable token (it is printed in the summary line), a
    note with no control character or line break."""
    for key, value in spec.items():
        if key == "expect":
            if (
                not isinstance(value, dict)
                or set(value) != {"old", "new"}
                or not all(word in OUTCOMES for word in value.values())
            ):
                raise Refused(f'expect {value!r} is not {{"old": <outcome>, "new": <outcome>}}')
        elif key == "control":
            if value is not True:
                raise Refused(f"control {value!r} is not true")
        elif key == "timeout":
            continue
        elif not isinstance(value, str):
            raise Refused(f"{key}: every value but expect, control and timeout must be a string")
        elif key == "id" and (not value or not value.isprintable() or any(c.isspace() for c in value)):
            raise Refused(f"id {value!r} is not one printable token")
        elif key == "note" and any(unicodedata.category(c) in BREAKS for c in value):
            raise Refused(f"note {value!r} holds a control character or a line break")


def read_batch(path: str, expect: bool, default_timeout: str) -> list[Entry]:
    """Every entry of a plain batch or an --expect batch, each checked before the first build or worktree."""
    try:
        with open(path, "rb") as f:
            specs = json.loads(f.read().decode("utf-8"))
    except (OSError, UnicodeDecodeError, json.JSONDecodeError) as e:
        raise Refused(f"batch {path}: {e}") from None
    if not isinstance(specs, list) or not specs:
        raise Refused(f"batch {path}: not a non-empty list of entries")
    entries: list[Entry] = []
    for index, spec in enumerate(specs, 1):
        if not isinstance(spec, dict):
            raise Refused(f"batch entry {index}: not an object")
        unknown = sorted(set(spec) - EXPECT_KEYS)
        if unknown:
            raise Refused(f"batch entry {index}: unknown keys {unknown}")
        if not expect and set(spec) - PLAIN_KEYS:
            raise Refused(f"batch entry {index}: an --expect key in a plain batch: {sorted(set(spec) - PLAIN_KEYS)}")
        try:
            _value_types(spec)
            entries.append(entry(spec, _entry_timeout(spec.get("timeout"), default_timeout), expect))
        except Refused as e:
            raise Refused(f"batch entry {index}: {e}") from None
        if expect and entries[-1].id in {e.id for e in entries[:-1]}:
            raise Refused(f"batch entry {index}: id {entries[-1].id!r} is not unique")
    return entries


def read_patch(path: str) -> str:
    try:
        with open(path, "rb") as f:
            return f.read().decode("utf-8")
    except (OSError, UnicodeDecodeError) as e:
        raise Refused(f"--patch {path}: {e}") from None


def single_spec(args: argparse.Namespace) -> dict[str, str]:
    """Single mode's flags as a batch entry's keys."""
    keys = ("file", "find", "replace", "test", "subtest", "py", "pkg")
    spec = {key: getattr(args, key) for key in keys if getattr(args, key) is not None}
    if args.patch is not None:
        spec["patch"] = read_patch(args.patch)
    return spec


def diff(c: Change) -> list[str]:
    lines = difflib.unified_diff(
        c.original.splitlines(keepends=True), c.mutant.splitlines(keepends=True), f"a/{c.file}", f"b/{c.file}"
    )
    return [line.rstrip("\n") for line in lines]


def _timed_out(evs: Sequence[Mapping[str, object]]) -> bool:
    """go test's own -timeout, as go1.27.4's -json shows it (measured): an output event starting `panic: test timed
    out after` from a test that ran and never ended (no pass, fail or skip), and the package's fail. A test that only
    prints those words, and then ends, is no timeout."""
    ended = {e.get("Test") for e in evs if e.get("Action") in ("pass", "fail", "skip") and e.get("Test")}
    unended = set(_started(evs)) - ended
    package_failed = any(e.get("Action") == "fail" and not e.get("Test") for e in evs)
    return package_failed and any(
        e.get("Action") == "output"
        and str(e.get("Output", "")).startswith("panic: test timed out after ")
        and e.get("Test") in unended
        for e in evs
    )


def judge_go(result: gorun.Result, t: Target) -> str:
    """The verdict comes from go test -json's actions (test2json's run, pass, fail and skip, from go test's framed
    result lines) whose Test is the designated full name, never from output text, which a t.Log can make look like a
    result line at any depth. A subtest's parent failing without the subtest's own fail is invalid."""
    evs = events(result.stdout)
    if _timed_out(evs):
        return "timeout"
    mine = {e.get("Action") for e in evs if e.get("Test") == t.full}
    if "run" not in mine or "skip" in mine:
        return "invalid"
    if "fail" in mine:
        return "red"
    failed = any(e.get("Action") == "fail" and e.get("Test") for e in evs)
    if result.exit == 0 and not result.timed_out and "pass" in mine and not failed:
        return "green"
    return "invalid"


def shown(result: gorun.Result) -> gorun.Result:
    """The run as a reader sees it: each -json event's Output text in place of its line (other lines kept)."""
    lines = []
    for line in result.stdout.splitlines():
        try:
            event = json.loads(line)
        except ValueError:
            lines.append(line)
            continue
        if isinstance(event, dict) and isinstance(event.get("Output"), str):
            lines.append(event["Output"].removesuffix("\n"))
        elif not isinstance(event, dict):
            lines.append(line)
    return dataclasses.replace(result, stdout="\n".join(lines))


def judge_py(result: gorun.Result, said: str, t: Target) -> str:
    """Red only when the shim's sole problem is the one failure and unittest's own count, the last `Ran N tests in`
    line (a test may write an earlier one), says 1; a failure beside a leak or a skip, or one of two tests, is
    invalid."""
    if result.timed_out:
        return "timeout"
    head = f"pyshim: {t.py}: "
    counts = re.findall(r"^Ran (\d+) tests? in ", result.stderr, re.MULTILINE)
    if result.exit == 1 and said == head + "failed: 1 failures, 0 errors" and counts[-1:] == ["1"]:
        return "red"
    if result.exit == 0 and said == head + "passed 1 tests":
        return "green"
    return "invalid"


def tail(result: gorun.Result) -> list[str]:
    lines = []
    for name, text in (("stderr", result.stderr), ("stdout", result.stdout)):
        kept = text.splitlines()[-TAIL:]
        if kept:
            lines += [f"{name} tail:", *(f"  {line}" for line in kept)]
    if result.timed_out:
        lines.append("killed by the wall clock")
    return lines


class Worktrees:
    """One detached worktree per revision for one run, reset between entries, so the Go build cache (keyed by the
    worktree's path) is reused; every one removed when the run ends, a stop included."""

    def __init__(self) -> None:
        self._trees: dict[str, tuple[str, str]] = {}  # rev -> (tmp, path)

    def __enter__(self) -> Worktrees:
        return self

    def __exit__(self, *exc: object) -> None:
        self.close()

    def at(self, rev: str, changes: tuple[Change, ...]) -> str:
        """The worktree at `rev`, clean, with `changes` committed under the throwaway identity."""
        if rev in self._trees:
            path = self._trees[rev][1]
            _git_ok("-C", path, *NO_HOOKS, "checkout", "-q", "--force", "--detach", rev)
            _git_ok("-C", path, "clean", "-q", "-ffdx")
        else:
            tmp = tempfile.mkdtemp(prefix="mutate-wt-")  # outside the repo: pytests' misplaced() walks gate/
            path = os.path.join(tmp, "wt")
            self._trees[rev] = (tmp, path)  # recorded first, so close() removes a half-made one
            _git_ok(*NO_HOOKS, "worktree", "add", "--detach", path, rev)
        for change in changes:
            with open(os.path.join(path, change.file), "wb") as f:
                f.write(change.mutant.encode("utf-8", errors="surrogateescape"))
        if changes:
            _git_ok("-C", path, *NO_HOOKS, "add", "--", *(c.file for c in changes))
            _git_ok("-C", path, *NO_HOOKS, "commit", "-q", "-m", "mutate.py plant", env=THROWAWAY)
        return path

    def close(self) -> None:
        """Remove each worktree; then this run's own paths must be gone from `git worktree list` and its temporary
        directories from disk. Worktrees this run did not add (another run's, a developer's) are never compared."""
        for tmp, path in self._trees.values():
            if _git("worktree", "remove", "--force", path).exit != 0:
                shutil.rmtree(path, ignore_errors=True)
                _git("worktree", "prune")
            shutil.rmtree(tmp, ignore_errors=True)
        porcelain = _git("worktree", "list", "--porcelain").stdout.splitlines()
        listed = {
            os.path.realpath(line.removeprefix("worktree ")) for line in porcelain if line.startswith("worktree ")
        }
        left = sorted(
            path for tmp, path in self._trees.values() if os.path.realpath(path) in listed or os.path.exists(tmp)
        )
        self._trees.clear()
        if left:
            raise Internal(f"a worktree was left: {', '.join(left)}")


def compiled(trees: Worktrees, rev: str, pkg: str, race: bool) -> frozenset[str]:
    """The repo-relative Go files ./<pkg>'s test build compiles at `rev`, from `go list -deps -test -json` (-race, a
    build tag, under --race) in the run's worktree at `rev`, unplanted: the GoFiles and CgoFiles of each listed package
    inside the tree (the package under test's test variants hold its test files), and the TestGoFiles and XTestGoFiles
    of the package named. A dependency's own test files are never counted: go list reports them, the build never
    compiles them."""
    wt = trees.at(rev, ())
    argv = ["go", "list", "-deps", "-test", "-json", *(["-race"] if race else []), "./" + pkg]
    result = gorun.run(argv, cwd=wt, env=_go_env(wt, race), timeout_s=LIST_TIMEOUT_S)
    if result.exit != 0 or result.timed_out:
        first = "killed by the wall clock" if result.timed_out else (result.stderr.strip().splitlines() or [""])[0]
        raise Refused(f"go list ./{pkg} at {rev[:12]}: exit {result.exit}: {first}")
    try:
        packages = jsonstream.parse(result.stdout.encode("utf-8"))
    except ValueError as e:
        raise Internal(f"go list ./{pkg} at {rev[:12]}: unreadable output: {e}") from None
    root = os.path.realpath(wt)
    files: set[str] = set()
    for package in packages:
        keys = ("GoFiles", "CgoFiles", *(() if package.get("DepOnly") else ("TestGoFiles", "XTestGoFiles")))
        for key in keys:
            for name in package.get(key) or ():
                path = os.path.realpath(os.path.join(str(package.get("Dir", "")), name))
                if path.startswith(root + os.sep):
                    files.add(os.path.relpath(path, root).replace(os.sep, "/"))
    return frozenset(files)


def _data(path: str) -> bool:
    """A path the go tool never compiles, so a .go file there is data: a component named testdata, or starting with
    "_" or "."."""
    return any(part == "testdata" or part.startswith(("_", ".")) for part in path.split("/"))


def check_compiled(entries: Sequence[Entry], race: bool, trees: Worktrees, head: str, batched: bool) -> None:
    """Refused: a .go plant in a file the Go test's build never compiles at the revision planted (a `//go:build
    ignore` file, a package the test does not import), which go test would pass unseen. A plant in any other file
    (data, JSON, testdata) is applied in the worktree, where the test reads it at run time."""
    listed: dict[tuple[str, str], frozenset[str]] = {}
    for index, e in enumerate(entries, 1):
        if e.new.py:
            continue
        sides = ((e.old_rev, e.old_changes), (e.new_rev, e.changes)) if e.old_rev else ((head, e.changes),)
        for rev, changes in sides:
            for change in changes:
                if not change.file.endswith(".go") or _data(change.file):
                    continue
                if (rev, e.pkg) not in listed:
                    listed[rev, e.pkg] = compiled(trees, rev, e.pkg, race)
                if change.file not in listed[rev, e.pkg]:
                    where = f"batch entry {index}: " if batched else ""
                    raise Stale(f"{where}{change.file} is not compiled by ./{e.pkg}'s test build")


def run_go(
    e: Entry, side: Target, args: argparse.Namespace, wt: str, *, raw: bool = False
) -> tuple[str, gorun.Result, list[str]]:
    """One Go run of `side` in `wt`, the worktree holding the committed plant; a designated subtest's probe must count
    exactly one run first; the `ran:` lines name every run at its depth. The result is the shown text; with `raw`,
    the run's -json events unchanged, from a go test without -v (go marks a t.Error line OutputType "error" only
    then)."""
    view = (lambda result: result) if raw else shown
    if side.levels:
        probe = _go(e, args, wt, pattern(side, probe=True), raw=raw)
        n = len(runs(events(probe.stdout), side))
        if n != 1:
            return "invalid", view(probe), [f"probe: {n} subtests run as {side.full}"]
    result = _go(e, args, wt, pattern(side, probe=False), raw=raw)
    names = ran(events(result.stdout), side) if side.levels else []
    return judge_go(result, side), view(result), [f"ran: {name}" for name in names]


def _go(e: Entry, args: argparse.Namespace, wt: str, run: str, *, raw: bool = False) -> gorun.Result:
    """go test -json -run `run` with the entry's -timeout, in `wt`, the worktree holding the committed plant; -v
    unless `raw` (go still writes every run action and its === RUN frame without it)."""
    argv = ["go", "test", "-json", "-count=1", *([] if raw else ["-v"]), "-run", run, "-timeout", e.timeout]
    if args.race:
        argv.append("-race")
    if args.cpu:
        argv += ["-cpu", args.cpu]
    argv.append("./" + e.pkg)
    # Never -trimpath: frame tables and line-anchored tests match file paths in stack frames.
    return gorun.run(argv, cwd=wt, env=_go_env(wt, args.race), timeout_s=seconds(e.timeout) + WALL_EXTRA_S)


def _go_env(wt: str, race: bool) -> dict[str, str]:
    """A go command's environment in `wt`: PWD names the worktree, so go reports its paths under it. Under --race,
    cgo is on (the race detector needs it), as the gate's race row turns it on for its own go only; without --race
    the environment's CGO_ENABLED passes through untouched (the gate pins 0)."""
    return {**os.environ, "PWD": wt, **({"CGO_ENABLED": "1"} if race else {})}


def _said(report: str, py: str) -> str:
    """The report file's last line from the shim about `py`, or ""."""
    try:
        with open(report, "rb") as f:
            lines = f.read().decode("utf-8", errors="replace").splitlines()
    except FileNotFoundError:
        return ""
    head = f"pyshim: {py}: "
    return next((line for line in reversed(lines) if line.startswith(head)), "")


def run_py(
    e: Entry, side: Target, scratch: str, trees: Worktrees, rev: str, changes: tuple[Change, ...]
) -> tuple[str, gorun.Result, str]:
    """The id under the pytests row's shim and flags, the copy's own shim, in the worktree at `rev` holding the
    plant, with the entry's timeout as its wall clock."""
    wt = trees.at(rev, changes)
    with tempfile.TemporaryDirectory(dir=scratch) as own:  # never in the worktree: git status would see it (#13a)
        report = os.path.join(own, "report")
        argv = [PYTHON, *rows.SHIM_FLAGS, os.path.join(wt, "gate", "runner", "pyshim.py"), wt, side.py, report]
        result = gorun.run(argv, cwd=wt, env={**os.environ, "PWD": wt}, timeout_s=seconds(e.timeout))
        said = _said(report, side.py)
    return judge_py(result, said, side), result, said


def run_args(race: bool = False, cpu: str | None = None) -> argparse.Namespace:
    """The arguments of a run, exactly the fields the run path reads: _go reads race and cpu; run_py reads none."""
    return argparse.Namespace(race=race, cpu=cpu)


def head_commit() -> str:
    """HEAD's full commit id."""
    return _git_ok("rev-parse", "--verify", "HEAD^{commit}").stdout.strip()


def pkg_of(spec: Mapping[str, object]) -> str | None:
    """The Go package directory of a spec as entry derives it: pkg without its leading ./ (never ././), else the
    directory of the first file the mutation names (a patch's first path), "." for a root file; None for py."""
    if "py" in spec:
        return None
    pkg = None if spec.get("pkg") is None else str(spec["pkg"])
    while pkg is not None and pkg.startswith("./") and len(pkg) > 2:  # printed as ./<pkg>: never ././
        pkg = pkg[2:]
    if pkg is not None:
        return pkg
    first = parse_patch(str(spec["patch"]))[0][0] if "patch" in spec else str(spec["file"])
    return os.path.dirname(first) or "."


def run_one(
    e: Entry, args: argparse.Namespace, scratch: str, trees: Worktrees, head: str
) -> tuple[str, gorun.Result, list[str]]:
    """One run of the entry's designated test against its mutation: the outcome, the run, and its notes (a Go
    subtest's probe or `ran:` lines; an invalid Python run's shim line)."""
    return run_side(e, e.target, args, scratch, trees, head, e.changes)


def run_side(
    e: Entry,
    side: Target,
    args: argparse.Namespace,
    scratch: str,
    trees: Worktrees,
    rev: str,
    changes: tuple[Change, ...],
    *,
    raw: bool = False,
) -> tuple[str, gorun.Result, list[str]]:
    """One side, in the run's worktree at `rev` holding `changes` committed: Python under the copy's shim, Go by go
    test there; with `raw`, a Go run's result holds its -json events unchanged (run_go). A Python run is the same
    either way."""
    if side.py:
        outcome, result, said = run_py(e, side, scratch, trees, rev, changes)
        return outcome, result, [f"report: {said or '(no pyshim line)'}"] if outcome == "invalid" else []
    return run_go(e, side, args, trees.at(rev, changes), raw=raw)


def details(outcome: str, result: gorun.Result, notes: list[str]) -> list[str]:
    """What a run shows before its outcome: the tails of an invalid one, then its notes."""
    return [*(tail(result) if outcome == "invalid" else []), *notes]


def record(head: str, python: bool) -> list[str]:
    """The run's facts: the head every run of plain and single mode is at, and the tools' versions."""
    version = gorun.run(["go", "version"], cwd=os.getcwd(), timeout_s=LOOKUP_TIMEOUT_S)
    lines = [f"head: {head}", f"go: {version.stdout.strip() or version.stderr.strip()}"]
    if python:
        interpreter = gorun.run([PYTHON, "--version"], cwd=os.getcwd(), timeout_s=LOOKUP_TIMEOUT_S)
        lines.append(f"python: {interpreter.stdout.strip() or interpreter.stderr.strip()}")
    return lines


def header(e: Entry, head: str = "") -> list[str]:
    """The entry's designated test (and, given the head, single mode's copy line), then each file's diff."""
    if e.target.py:
        named = [f"py: {e.target.py}", *([f"copy: detached worktree at {head}"] if head else [])]
    else:
        named = [f"test: {e.target.test}", f"package: ./{e.pkg}"]
        if e.target.levels:
            named.append(f"subtest: {e.target.full}")
    return [*named, f"timeout: {e.timeout}", *(line for change in e.changes for line in diff(change))]


def expect_header(e: Entry) -> list[str]:
    """An --expect entry's designated tests at each revision, its timeout, and its plant: once when both revisions'
    plants print alike, else each, built on its own revision's file."""
    named = [
        f"{side}: {t.py or t.full} at {rev[:12]}"
        for side, t, rev in (("old", e.old, e.old_rev), ("new", e.new, e.new_rev))
    ]
    package = [] if e.new.py else [f"package: ./{e.pkg}"]
    old = [line for change in e.old_changes for line in diff(change)]
    new = [line for change in e.changes for line in diff(change)]
    both = [f"plant at old {e.old_rev[:12]}:", *old, f"plant at new {e.new_rev[:12]}:", *new]
    plant = ["control: the real code"] if e.control else new if old == new else both
    return [f"entry {e.id}", f"note: {e.note}", *named, *package, f"timeout: {e.timeout}", *plant]


def _parse_args(argv: Sequence[str]) -> argparse.Namespace:
    parser = _Parser(prog="gate/bench/mutate.py")
    parser.add_argument("--file")
    parser.add_argument("--find")
    parser.add_argument("--replace")
    parser.add_argument("--patch")
    parser.add_argument("--test")
    parser.add_argument("--subtest")
    parser.add_argument("--py")
    parser.add_argument("--pkg")
    parser.add_argument("--batch")
    parser.add_argument("--expect")
    parser.add_argument("--timeout", default="120s")
    parser.add_argument("--race", action="store_true")
    parser.add_argument("--cpu")
    parser.add_argument("--repeat", type=int)
    parser.add_argument("--load", action="store_true")
    args = parser.parse_args(argv)
    singles = (args.file, args.find, args.replace, args.patch, args.test, args.subtest, args.py, args.pkg, args.repeat)
    if args.batch is not None and args.expect is not None:
        raise Refused("--batch and --expect exclude each other")
    if (args.batch, args.expect) != (None, None) and (any(value is not None for value in singles) or args.load):
        raise Refused(
            "--batch and --expect take no --file, --find, --replace, --patch, --test, --subtest, --py, --pkg, --repeat"
            " or --load"
        )
    if (args.repeat is None) != (not args.load):
        raise Refused("--repeat N and --load go together")
    if args.repeat is not None and args.repeat < 1:
        raise Refused("--repeat must be at least 1")
    seconds(args.timeout)
    return args


def _print(lines: Sequence[str]) -> None:
    for line in lines:
        print(line)
    sys.stdout.flush()


def single(e: Entry, args: argparse.Namespace, scratch: str, trees: Worktrees, head: str) -> tuple[int, list[str]]:
    _print([*header(e, head), *record(head, bool(e.target.py))])
    outcome, result, notes = run_one(e, args, scratch, trees, head)
    return (0 if outcome == "red" else 1), [*details(outcome, result, notes), f"outcome: {outcome}"]


def repeat(e: Entry, args: argparse.Namespace, scratch: str, trees: Worktrees, head: str) -> tuple[int, list[str]]:
    _print([*header(e, head), *record(head, bool(e.target.py))])
    caught = 0
    with stress.hogs(stress.hog_count(), sys.executable) as procs:
        _print([f"load: {len(procs)} hogs, pids {' '.join(str(p) for p in sorted(p.pid for p in procs))}"])
        for n in range(1, args.repeat + 1):
            outcome, _, _ = run_one(e, args, scratch, trees, head)
            caught += outcome == "red"
            _print([f"run {n}/{args.repeat}: {outcome}"])
    return (0 if caught else 1), [f"caught {caught}/{args.repeat}"]


def batch(
    entries: list[Entry], args: argparse.Namespace, scratch: str, trees: Worktrees, head: str
) -> tuple[int, list[str]]:
    _print(record(head, any(e.target.py for e in entries)))
    counts = dict.fromkeys(OUTCOMES, 0)
    for index, e in enumerate(entries, 1):
        _print([f"entry {index}", f"note: {e.note}", *header(e)])
        with tempfile.TemporaryDirectory(dir=scratch) as own:
            outcome, result, notes = run_one(e, args, own, trees, head)
        counts[outcome] += 1
        _print([*details(outcome, result, notes), f"entry {index}: {outcome}"])
    summary = ", ".join(f"{name} {counts[name]}" for name in OUTCOMES)
    return (0 if counts["red"] == len(entries) else 1), [f"counts: {summary}"]


def expect(
    entries: list[Entry], args: argparse.Namespace, scratch: str, trees: Worktrees, head: str
) -> tuple[int, list[str]]:
    """Each entry at its old and its new revision, in the run's one worktree per revision (reset between entries);
    exit 0 only when every outcome is the one expected."""
    _print(record(head, any(e.new.py for e in entries)))
    outcomes: dict[str, tuple[str, ...]] = {}
    for e in entries:
        _print(expect_header(e))
        got = []
        sides = (
            ("old", e.old_rev, e.old, e.expect[0], e.old_changes),
            ("new", e.new_rev, e.new, e.expect[1], e.changes),
        )
        for name, rev, side, want, changes in sides:
            with tempfile.TemporaryDirectory(dir=scratch) as own:
                outcome, result, notes = run_side(e, side, args, own, trees, rev, changes)
            got.append(outcome)
            _print([*details(outcome, result, notes), f"entry {e.id} {name} {rev[:12]}: {outcome} (expected {want})"])
        outcomes[e.id] = tuple(got)
    differing = [e.id for e in entries if outcomes[e.id] != e.expect]
    kept = len(entries) - len(differing)
    summary = f"expect: {len(entries)} entries, {kept} as expected; differing: {', '.join(differing) or 'none'}"
    return (1 if differing else 0), [summary]


def mutate(args: argparse.Namespace) -> tuple[int, list[str]]:
    if args.expect is not None:
        entries = read_batch(args.expect, True, args.timeout)
    elif args.batch is not None:
        entries = read_batch(args.batch, False, args.timeout)
    else:
        entries = [entry(single_spec(args), args.timeout)]
    python = any(e.old.py or e.new.py for e in entries)
    if python and (args.race or args.cpu):
        raise Refused("--race and --cpu apply to go test: not with py")
    if args.cpu is not None and len(args.cpu.split(",")) > 1 and any(e.old.levels or e.new.levels for e in entries):
        raise Refused(f"a subtest with --cpu {args.cpu}: go test runs it once per value")
    head = head_commit()
    with tempfile.TemporaryDirectory(prefix="mutate-") as scratch, Worktrees() as trees:
        check_compiled(entries, args.race, trees, head, (args.batch, args.expect) != (None, None))
        if args.expect is not None:
            return expect(entries, args, scratch, trees, head)
        if args.batch is not None:
            return batch(entries, args, scratch, trees, head)
        if args.repeat is not None:
            return repeat(entries[0], args, scratch, trees, head)
        return single(entries[0], args, scratch, trees, head)


def main(argv: Sequence[str]) -> int:
    signal.signal(signal.SIGCHLD, signal.SIG_DFL)
    term.install()
    try:
        code, lines = mutate(_parse_args(argv))
    except Helped:
        return 0
    except Refused as e:
        code, lines = 2, [f"error: refused: {e}"]
    except BaseException as e:  # every other failure, a stop included, is exit 2 with its reason
        print(f"error: internal error: {type(e).__name__}: {e}", flush=True)
        raise SystemExit(2) from e
    _print(lines)
    return code


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
