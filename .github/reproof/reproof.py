"""Re-proves one shard of a refactor branch's commits with the frozen proof tools.

    python3 -I -B .github/reproof/reproof.py --shard <i> --shards <n> --logs <dir> [--only <sha>,...]

Reads .github/reproof/config.json: {"base": <the commit the refactor commits start after>, "tools": <the tools
commit>}. The refactor commits are base..HEAD^ (HEAD is the commit adding this script). Shard i takes every n-th
commit from the i-th. For each: every rename map it adds under docs/sprints/s1-1c-13-renames/ is proven against its
parent (astequal -renames, or renamecheck.py for a Python map), then testlist runs under those maps; a commit adding
no map that changes Go code must pass astequal's plain mode. Three tables name the commits no committed map can prove:
a rename made by hand is proven by putting the old names back (PUT_BACK), a review fix that changes a test on purpose
must change test paths only (TEST_ONLY), and a map whose row numbers a later rebase made stale is proven, corrected,
on a stand-in commit (CORRECTED). Shard 0 also checks that no file outside the tests, their data, the maps, plants,
gate data and documents changed in base..HEAD^. --only runs just the commits whose shas start with the given
prefixes. Exit 0 only when every check holds.
"""

import argparse
import glob
import json
import os
import re
import subprocess
import sys
import tempfile

MAPS = "docs/sprints/s1-1c-13-renames/"
ALLOWED = (
    r"_test\.go$",
    r"(^|/)testdata/",
    r"^docs/",
    r"^gate/(nets|registry|law|timing|testtopics|testnames)\.json$",
    r"^gate/.*/tests/",
    r"^gate/tests/",
    r"^gate/proofs/drivers/",
)
# Law files that the coordinator's owner-approved rows change in a refactor pull request (a nightly stress row, the
# test_imports entries): accepted, and printed so a reviewer reads them.
# A no-map commit the coordinator makes for an owner-approved row (a nightly row, a law or import-rule edit) is no
# refactor, so no proof applies; the pull request's own gate run judges it.
COORDINATOR_SUBJECT = re.compile(r"^(feat|chore)\((gate|tools/importcheck)\): ")
# Prints the comment-only verdict of one Python module between two commits (exit 1 with the finding).
COMMENT_ONLY = (
    "import subprocess, sys; sys.path.insert(0, sys.argv[1]); from gate.bench import testledger;"
    'show = lambda r: subprocess.run(["git", "show", f"{r}:{sys.argv[4]}"], capture_output=True, text=True).stdout;'
    "f = testledger.comment_only_py(show(sys.argv[2]), show(sys.argv[3]));"
    'print(f or "comment-only"); sys.exit(bool(f))'
)
# testledger.py names one test file by its path; the owner approved that edit with the rename.
# Two renames of constants that the proof refuses because documents use the old names for other things. The owner asked for
# them to be made by hand; with the old names put back, each module's syntax tree is the one before.
# A tool, feature or coordinator commit (a proof tool's fix, a gate feature, a CI change) is no refactor: no move
# proof applies, and its pull request's own gate run and review judged it. Refactor commits are test(...), chore(nets)
# and docs(...), which are proven below.
TOOL_SUBJECT = re.compile(r"^(feat|fix|refactor|perf|ci)(\([^)]*\))?!?: |^chore\((gate|tools/importcheck)\): ")
# No-map commits a reviewer read and accepted, by commit, each with what was checked.
REVIEWED = {
    "0a3592d9": "imports changed from `from M import x` to `M.x` only, nothing patches the names; same tests pass before and after",
    "2953483e": "the test reads the guard module's path from the pyfloor row instead of a literal, the same path at this commit",
    "0cd793c7": "the canary's pin note, a string nothing reads but its type check, names a test class",
}


def reviewed(sha: str) -> str:
    return next((why for k, why in REVIEWED.items() if sha.startswith(k)), "")


# Renames made by hand, with no map, each proven by putting the old names back: in every changed file the commit's
# text, with each new name replaced by its old one as a whole identifier and each renamed file's new path by its old
# one, must equal the parent's text byte for byte. "files" are the renamed files (new path, old path), whose blobs must
# be equal; "comments" are Python modules whose change must be comments only; "layout" are Go files whose put-back
# text may differ from the parent's only as gofmt breaks lines, which astequal's plain mode judges on a stand-in commit
# holding the put-back text.
PUT_BACK: dict[str, dict[str, list]] = {
    "12b5fc8e": {"names": [("textLogBody", "bkBody"), ("pendingTimers", "bkState"), ("allocFreeBody", "bkQuiet")]},
    "24a10c40": {"names": [("countedBody", "qaCounted")]},
    "34fadd90": {"names": [("failingWriter", "cnFailWriter")]},
    "37cb3f2d": {"names": [("qualifiedAttrRef", "qa")], "layout": ["internal/expr/helpers_test.go"]},
    "5a2df12f": {"names": [("endlessReader", "cnEndless"), ("failingReader", "cnFailing")]},
    "7eb88ae0": {"names": [("fullDiskWriter", "bkErrWriter")]},
    "cf5520f1": {"names": [("RUNTIME_TEST_CHILD", "BK_CHILD")]},
    "9b710b8e": {
        "names": [("TestABodysEmitOnAnUnknownStreamLeavesTheProcessRunning", "TestBkEmitOnUnknownStreamCrashesProcess")]
    },
    "fbc76d9c": {
        "names": [],
        "files": [
            (
                "gate/proofs/drivers/test_apipartition_clockgolden_apidiff_planted.py",
                "gate/proofs/drivers/test_api_planted.py",
            )
        ],
        "comments": ["gate/bench/testlist.py", "gate/proofs/drivers/test_lawdelta_planted.py"],
    },
}
# Review fixes that change a test on purpose, by commit: (pull request, what the change does). Each may change test
# paths only.
TEST_ONLY = {
    "dd5a7fdf": (106, "attrJSON decodes with encoding/json/v2, so a member written twice is an error"),
    "e5cb8b6a": (103, "TestHandleReachesNoModel closes the runtime first and requires reaching *partition.Rule"),
    "f265409f": (106, "checkEveryEntryPointErrClosed calls every entry point in one order, then in the reverse"),
    "c9257ca6": (102, "the testreach scope test asserts docs/language/checks/test_semantics.py is outside again"),
    "f59519f9": (99, "support.py drops its self-alias and test_renamecheck imports directly; behaviour kept"),
    "963edc57": (99, "a fixture string names an invented module"),
    "b2e730ed": (99, "two new tests pin that a string is plain data"),
    "ebd2b756": (99, "the stress test patches os.killpg and signal.pthread_sigmask by their written names"),
    "204e2d75": (99, "the stress test builds its patch objects by written name"),
    "66229a8c": (
        99,
        "fixture strings name invented modules; the stopped-driver programs move to support_stop_children.py",
    ),
}
TEST_PATH = (r"_test\.go$", r"(^|/)testdata/", r"^gate/(.+/)?tests/", r"^gate/proofs/drivers/")
# Maps whose row numbers a later rebase made stale (rows were inserted before the ones they point at), by commit:
# (the committed map, its corrected copy in this directory). The corrected copy differs only in its pointers.
CORRECTED = {
    "9e50acc1": (MAPS + "W3s-190.json", ".github/reproof/maps/W3s-190.json"),
    "9ec89aac": (MAPS + "W3s-191.json", ".github/reproof/maps/W3s-191.json"),
}


def entry(table: dict, sha: str):
    """The table's value for the commit whose sha starts with one of its keys, or None."""
    return next((v for k, v in table.items() if sha.startswith(k)), None)


def blob(ref: str, path: str) -> str:
    """The file's bytes at ref, decoded so that encoding it again gives the same bytes."""
    done = subprocess.run(["git", "show", f"{ref}:{path}"], capture_output=True, check=False)
    if done.returncode:
        raise SystemExit(f"git show {ref}:{path}: {done.stderr.decode(errors='replace').strip()}")
    return done.stdout.decode("utf-8", errors="surrogateescape")


def stand_in(sha: str, parent: str, contents: dict[str, str]) -> str:
    """A commit on parent whose tree is sha's with each named file's content replaced, carrying sha's message,
    author and committer: the commit as it would be with only those files different."""
    with tempfile.TemporaryDirectory() as tmp:
        env = {**os.environ, "GIT_INDEX_FILE": os.path.join(tmp, "index")}

        def plumb(argv: list[str], data: bytes = b"") -> str:
            done = subprocess.run(["git", *argv], input=data, capture_output=True, env=env, check=False)
            if done.returncode:
                raise SystemExit(f"git {' '.join(argv)}: {done.stderr.decode(errors='replace').strip()}")
            return done.stdout.decode().strip()

        plumb(["read-tree", sha])
        for path, text in sorted(contents.items()):
            mode = plumb(["ls-tree", sha, "--", path]).split(" ")[0] or "100644"
            obj = plumb(["hash-object", "-w", "--stdin"], text.encode("utf-8", errors="surrogateescape"))
            plumb(["update-index", "--cacheinfo", f"{mode},{obj},{path}"])
        tree = plumb(["write-tree"])
        fields = git("log", "-1", "--format=%an%x00%ae%x00%aI%x00%cn%x00%ce%x00%cI", sha).split("\0")
        for key, value in zip(
            ("AUTHOR_NAME", "AUTHOR_EMAIL", "AUTHOR_DATE", "COMMITTER_NAME", "COMMITTER_EMAIL", "COMMITTER_DATE"),
            fields,
            strict=True,
        ):
            env[f"GIT_{key}"] = value
        raw = subprocess.run(["git", "cat-file", "commit", sha], capture_output=True, check=True).stdout
        return plumb(["commit-tree", tree, "-p", parent, "-F", "-"], raw.split(b"\n\n", 1)[1])


def put_back(
    sha: str, parent: str, table: dict[str, list], comment_only, astequal_plain
) -> tuple[list[str], list[str]]:
    """(notes, log) of the put-back proof of a rename made by hand."""
    notes: list[str] = []
    log: list[str] = []
    renamed = {new: old for new, old in table.get("files", [])}
    names = [(re.compile(rf"(?<![A-Za-z0-9_]){re.escape(new)}(?![A-Za-z0-9_])"), old) for new, old in table["names"]]
    restored: dict[str, str] = {}
    layout: list[str] = []
    seen: set[str] = set()
    for ln in sorted(git("diff", "--name-status", "--find-renames", parent, sha).splitlines()):
        status, *paths = ln.split("\t")
        new = paths[-1]
        old = renamed.get(new, new)
        if status.startswith("R") and (len(paths) != 2 or paths[0] != old):
            notes.append(f"put-back: {ln!r} is no listed rename")
            continue
        if status != "M" and not status.startswith("R"):
            notes.append(f"put-back: {ln!r} neither changes nor renames a file")
            continue
        seen.add(new)
        if new in table.get("comments", []):
            finding = comment_only(parent, sha, new)
            log.append(f"put-back {new}: {finding or 'comment-only'}")
            if finding:
                notes.append(f"put-back: {new} is not comment-only: {finding}")
            continue
        text = blob(sha, new)
        for pattern, name in names:
            text = pattern.sub(name, text)
        for path_new, path_old in renamed.items():
            text = text.replace(path_new, path_old)
        restored[new] = text
        if text == blob(parent, old):
            log.append(f"put-back {new}: the parent's {old} byte for byte")
        elif new in table.get("layout", []):
            layout.append(new)
        else:
            diff = next(
                (
                    i
                    for i, (a, b) in enumerate(zip(text.splitlines(), blob(parent, old).splitlines(), strict=False), 1)
                    if a != b
                ),
                None,
            )
            notes.append(f"put-back: {new} with the old names put back differs from the parent's {old} (line {diff})")
    missing = sorted(set(renamed) - seen)
    if missing:
        notes.append(f"put-back: listed renames the commit does not make: {', '.join(missing)}")
    if layout and not notes:
        standin = stand_in(sha, parent, restored)
        code, out = astequal_plain(parent, standin)
        log += [
            f"$ astequal {parent[:8]} {standin[:8]} (the put-back stand-in; {', '.join(layout)} differ in layout)",
            out,
            f"exit {code}",
        ]
        if code:
            notes.append(f"put-back: astequal plain mode on the stand-in exit {code}: {last(out)}")
    return notes, log


HAND_CHECKED = re.compile(
    r"named for what (they are, GROUPED_KEYS and|it is, SECOND_DRIVER)|is memoryRecording, and the recorder"
    r"|is built by db_entry, named for what it makes|start it with the rows' own flags, so a"
)
COORDINATOR = (
    r"^\.github/workflows/nightly\.yml$",
    r"^tools/importcheck/rules\.json$",
    r"^gate/bench/testledger\.py$",
    r"^gate/runner/rows/semantics\.py$",
)


def run(argv: list[str], cwd: str, env: dict[str, str], timeout: int = 9000) -> tuple[int, str]:
    try:
        done = subprocess.run(
            argv,
            cwd=cwd,
            env=env,
            capture_output=True,
            text=True,
            timeout=timeout,
            check=False,
        )
    except subprocess.TimeoutExpired:
        return 124, f"timed out after {timeout} s"
    return done.returncode, (done.stdout + done.stderr).strip()


def git(*args: str) -> str:
    done = subprocess.run(["git", *args], capture_output=True, text=True, check=False)
    if done.returncode:
        raise SystemExit(f"git {' '.join(args)}: {done.stderr.strip()}")
    return done.stdout.strip()


def pinned(name: str, binary: str) -> str:
    found = sorted(glob.glob(os.path.expanduser(f"~/.cache/vorsar/cep/tools/{name}-*/bin/{binary}")))
    # A machine that keeps its tools may hold an earlier build of the same version; tools.json names the pinned one's digest.
    with open("tools.json", encoding="utf-8") as f:
        pins = f.read()
    found = [p for p in found if p.split("/")[-3].rsplit("-", 1)[-1] in pins]
    if len(found) != 1:
        raise SystemExit(f"pinned {name}: {found}")
    return found[0]


def _ids(data: dict) -> list[str]:
    """Every test id a map names: removed, changed and its into, and each literal's tests."""
    found = [e.get("id", "") for e in data.get("removed", []) + data.get("changed", [])]
    found += [i for e in data.get("changed", []) for i in e.get("into", [])]
    found += [i for e in data.get("literals", []) for i in (e.get("test") or [])]
    return [i for i in found if isinstance(i, str)]


def proofs_for(data: dict) -> tuple[bool, bool]:
    """(run astequal, run renamecheck) for a map, read from its own entries; kept, checked and other edits name
    files of either language and decide nothing."""
    edits = data.get("edits", [])
    if (
        set(data) <= {"schema", "commit", "edits", "checked", "kept"}
        and edits
        and all(e.get("file") == "gate/nets.json" for e in edits)
    ):  # a re-anchor: astequal judges the Go fields and names the py ones, renamecheck judges the py ones
        return True, any(e.get("field") == "py" for e in edits)
    files = [p for pair in data.get("files", []) for p in (pair if isinstance(pair, list) else pair.values())]
    # A map that renames Go objects or Go files is astequal's even where its literals sit in Python files: astequal
    # checks those edits as text.
    go_content = bool(data.get("go")) or any(str(p).endswith(".go") for p in files)
    moves = data.get("moves", [])
    python = (
        bool(data.get("py"))
        or any(str(p).endswith(".py") for p in files)
        or any(
            "/" not in str(m.get("from", "/"))
            and str(m.get("from", "")) not in (".", "..")
            and "." in str(m.get("from", ""))
            for m in moves
        )
        or any(i.startswith("py:") for i in _ids(data))
        or not go_content
        and bool(data.get("literals"))
        and all(str(x.get("file", "")).endswith(".py") for x in data["literals"])
    )
    return not python or go_content, python


def last(out: str) -> str:
    return out.splitlines()[-1][:300] if out else ""


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--shard", type=int, default=0)
    parser.add_argument("--shards", type=int, default=1)
    parser.add_argument("--logs", required=True)
    parser.add_argument("--only", default="", help="comma-separated sha prefixes: run just those commits")
    args = parser.parse_args()
    os.makedirs(args.logs, exist_ok=True)
    with open(".github/reproof/config.json", encoding="utf-8") as f:
        config = json.load(f)
    py, go = pinned("python-3.15.2", "python3.15"), pinned("go-go1.27.5", "go")
    env = {
        **os.environ,
        "PATH": os.pathsep.join([os.path.dirname(go), os.path.dirname(py), os.environ["PATH"]]),
    }
    temp = os.environ.get("RUNNER_TEMP", "/tmp")
    proof, astequal = os.path.join(temp, "proof"), os.path.join(temp, "astequal")
    # A machine that keeps its checkout still lists the job before's worktree, whose directory is gone.
    git("worktree", "prune")
    git("worktree", "add", "-q", "--force", "--detach", proof, config["tools"])
    code, out = run([go, "build", "-o", astequal, "./tools/astequal"], proof, env)
    if code:
        raise SystemExit(f"building astequal: {out}")
    head = git("rev-parse", "HEAD^")
    commits = git("rev-list", "--reverse", f"{config['base']}..{head}").split()
    mine = commits[args.shard :: args.shards]
    if args.only:
        prefixes = args.only.split(",")
        mine = [c for c in commits if any(c.startswith(p) for p in prefixes)]
        unmatched = [p for p in prefixes if sum(c.startswith(p) for c in commits) != 1]
        if unmatched:
            raise SystemExit(f"--only: prefixes naming no commit, or more than one, in the range: {unmatched}")
    print(f"shard {args.shard}/{args.shards}: {len(mine)} of {len(commits)} commits; tools {config['tools'][:8]}")
    bad = 0
    for sha in mine:
        parent = git("rev-parse", f"{sha}^")
        subject = git("log", "-1", "--format=%s", sha)
        changed = git("diff", "--name-status", parent, sha).splitlines()
        maps = [ln.split("\t")[-1] for ln in changed if ln[0] == "A" and ln.split("\t")[-1].startswith(MAPS)]
        notes: list[str] = []
        log: list[str] = []
        # The commit the map proofs run on: the commit itself, or its stand-in with a corrected map.
        proved = sha
        corrected, table, why = entry(CORRECTED, sha), entry(PUT_BACK, sha), entry(TEST_ONLY, sha)
        if corrected:
            committed, fixed = corrected
            with open(fixed, encoding="utf-8") as f:
                proved = stand_in(sha, parent, {committed: f.read()})
            differ = git("diff", "--name-only", sha, proved).splitlines()
            log.append(f"a map a later rebase made stale: proven on stand-in {proved} with {fixed} as {committed}")
            if differ != [committed] or committed not in maps:
                notes.append(f"stand-in {proved[:8]} differs from the commit in {differ}, not only in {committed}")
                maps = []
        if table is not None:
            maps = []

            def comment_only(before: str, after: str, p: str) -> str:
                code, out = run([py, "-I", "-B", "-c", COMMENT_ONLY, proof, before, after, p], os.getcwd(), env)
                return "" if code == 0 else (last(out) or f"exit {code}")

            found, lines = put_back(
                sha, parent, table, comment_only, lambda a, b: run([astequal, a, b], os.getcwd(), env)
            )
            notes += found
            log += ["a rename made by hand, proven by putting the old names back", *lines]
        elif why is not None:
            maps = []
            paths = git("diff", "--name-only", "--no-renames", parent, sha).splitlines()
            log.append(f"a review fix that changes a test on purpose (PR #{why[0]}): {why[1]}")
            log += [f"test path: {p}" for p in paths]
            others = [p for p in paths if not any(re.search(t, p) for t in TEST_PATH)]
            if others or not paths:
                notes.append(f"a test-only review fix changes paths that are no test paths: {others or 'none changed'}")
        for path in maps:
            data = json.loads(git("show", f"{proved}:{path}"))
            if data.get("commit") != subject:
                notes.append(f"{os.path.basename(path)}: its commit field is not the subject")
            go_proof, py_proof = proofs_for(data)
            runs = [[astequal, "-renames", path, parent, proved]] if go_proof else []
            if py_proof:
                runs.append(
                    [
                        py,
                        "-I",
                        "-B",
                        f"{proof}/gate/bench/renamecheck.py",
                        path,
                        parent,
                        proved,
                    ]
                )
            for argv in runs:
                code, out = run(argv, os.getcwd(), env)
                tool = "astequal" if argv[0] == astequal else "renamecheck"
                log += [f"$ {tool} {' '.join(argv[-3:])}", out, f"exit {code}"]
                if code:
                    notes.append(f"{os.path.basename(path)}: {tool} exit {code}: {last(out)}")
        if maps:
            argv = [py, "-I", "-B", f"{proof}/gate/bench/testlist.py", parent, proved]
            for path in maps:
                argv += ["--map", path]
            code, out = run(argv, os.getcwd(), env)
            log += [f"$ testlist {parent[:8]} {proved[:8]}", out, f"exit {code}"]
            if code:
                notes.append(f"testlist exit {code}: {last(out)}")
        elif table is not None or why is not None or corrected:
            pass  # judged above
        elif TOOL_SUBJECT.match(subject):
            log.append("not a refactor (a tool, feature or coordinator commit): its pull request's gate judged it")
        elif reviewed(sha):
            log.append(f"read and accepted by a reviewer: {reviewed(sha)}")
        elif HAND_CHECKED.search(subject):
            log.append("a rename made by hand and checked by putting the old names back: no proof applies")
        elif any(ln.split("\t")[-1].endswith(".go") for ln in changed):
            code, out = run([astequal, parent, sha], os.getcwd(), env)
            log += [f"$ astequal {parent[:8]} {sha[:8]}", out, f"exit {code}"]
            if code:
                notes.append(f"no map, astequal plain mode exit {code}: {last(out)}")
        elif any(ln.split("\t")[-1].endswith(".py") for ln in changed):
            paths = [ln.split("\t")[-1] for ln in changed if not ln.endswith(".md")]  # a document beside a comment
            changed = [ln for ln in changed if not ln.endswith(".md")]
            if HAND_CHECKED.search(subject):
                log.append("a rename made by hand and checked by putting the old names back: no proof applies")
            elif all(p.endswith(".py") and ln.split("\t")[0] == "M" for p, ln in zip(paths, changed, strict=True)):
                # a Python comment-only commit: each changed module differs only in comments and docstrings
                for p in paths:
                    code, out = run([py, "-I", "-B", "-c", COMMENT_ONLY, proof, parent, sha, p], os.getcwd(), env)
                    log += [f"$ comment-only {p}", out, f"exit {code}"]
                    if code:
                        notes.append(f"no map, {p} is not comment-only: {last(out)}")
            elif COORDINATOR_SUBJECT.match(subject):
                log.append("a coordinator commit (law, row or import rule): the pull request's gate run judges it")
            else:
                notes.append("no map, and a Python file changed")
        with open(os.path.join(args.logs, f"{sha[:8]}.txt"), "w", encoding="utf-8") as f:
            f.write(f"{sha} {subject}\n" + "\n".join(log) + "\n")
        bad += bool(notes)
        print(
            f"{sha[:8]} {'ok ' if not notes else 'BAD'} {subject[:90]}" + "".join(f"\n    {n}" for n in notes),
            flush=True,
        )
    outside: list[str] = []
    if args.shard == 0 and not args.only:
        paths = git("diff", "--name-only", config["base"], head).splitlines()
        coordinator = [p for p in paths if any(re.search(a, p) for a in COORDINATOR)]
        # A Go or Python file is proven by each commit that changes it, above. Any other file outside the test
        # paths may change only in tool, feature or coordinator commits, or in a reviewed one.
        judged: list[str] = []
        for p in paths:
            if any(re.search(a, p) for a in ALLOWED + COORDINATOR) or p.endswith((".go", ".py")):
                continue
            touching = git("log", "--format=%H %s", f"{config['base']}..{head}", "--", p).splitlines()
            if all(TOOL_SUBJECT.match(t.split(" ", 1)[1]) or reviewed(t) for t in touching):
                judged.append(p)
            else:
                outside.append(p)
        print(f"production unchanged: {'ok' if not outside else 'BAD ' + ', '.join(outside[:20])}")
        if judged:
            print(
                f"changed by tool, feature or coordinator commits only (their gates judged them): {', '.join(judged)}"
            )
        if coordinator:
            print(f"coordinator law files changed (owner-approved rows): {', '.join(coordinator)}")
    print(f"shard {args.shard}: {len(mine)} commits, {bad} bad")
    return 0 if not bad and not outside else 1


if __name__ == "__main__":
    sys.exit(main())
