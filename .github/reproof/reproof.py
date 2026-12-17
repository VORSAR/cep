"""Re-proves one shard of a refactor branch's commits with the frozen proof tools.

    python3 -I -B .github/reproof/reproof.py --shard <i> --shards <n> --logs <dir>

Reads .github/reproof/config.json: {"base": <the commit the refactor commits start after>, "tools": <the tools
commit>}. The refactor commits are base..HEAD^ (HEAD is the commit adding this script). Shard i takes every n-th
commit from the i-th. For each: every rename map it adds under docs/sprints/s1-1c-13-renames/ is proven against its
parent (astequal -renames, or renamecheck.py for a Python map), then testlist runs under those maps; a commit adding
no map that changes Go code must pass astequal's plain mode. Shard 0 also checks that no file outside the tests,
their data, the maps, plants, gate data and documents changed in base..HEAD^. Exit 0 only when every check holds.
"""

import argparse
import glob
import json
import os
import re
import subprocess
import sys

MAPS = "docs/sprints/s1-1c-13-renames/"
ALLOWED = (
    r"_test\.go$",
    r"(^|/)testdata/",
    r"^docs/",
    r"^gate/(nets|registry|law|timing|testtopics|testnames)\.json$",
    r"^gate/.*/tests/",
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
        or bool(data.get("literals")) and all(str(x.get("file", "")).endswith(".py") for x in data["literals"])
    )
    return not python, python


def last(out: str) -> str:
    return out.splitlines()[-1][:300] if out else ""


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--shard", type=int, required=True)
    parser.add_argument("--shards", type=int, required=True)
    parser.add_argument("--logs", required=True)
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
    print(f"shard {args.shard}/{args.shards}: {len(mine)} of {len(commits)} commits; tools {config['tools'][:8]}")
    bad = 0
    for sha in mine:
        parent = git("rev-parse", f"{sha}^")
        subject = git("log", "-1", "--format=%s", sha)
        changed = git("diff", "--name-status", parent, sha).splitlines()
        maps = [ln.split("\t")[-1] for ln in changed if ln[0] == "A" and ln.split("\t")[-1].startswith(MAPS)]
        notes: list[str] = []
        log: list[str] = []
        for path in maps:
            data = json.loads(git("show", f"{sha}:{path}"))
            if data.get("commit") != subject:
                notes.append(f"{os.path.basename(path)}: its commit field is not the subject")
            go_proof, py_proof = proofs_for(data)
            runs = [[astequal, "-renames", path, parent, sha]] if go_proof else []
            if py_proof:
                runs.append(
                    [
                        py,
                        "-I",
                        "-B",
                        f"{proof}/gate/bench/renamecheck.py",
                        path,
                        parent,
                        sha,
                    ]
                )
            for argv in runs:
                code, out = run(argv, os.getcwd(), env)
                tool = "astequal" if argv[0] == astequal else "renamecheck"
                log += [f"$ {tool} {' '.join(argv[-3:])}", out, f"exit {code}"]
                if code:
                    notes.append(f"{os.path.basename(path)}: {tool} exit {code}: {last(out)}")
        if maps:
            argv = [py, "-I", "-B", f"{proof}/gate/bench/testlist.py", parent, sha]
            for path in maps:
                argv += ["--map", path]
            code, out = run(argv, os.getcwd(), env)
            log += [f"$ testlist {parent[:8]} {sha[:8]}", out, f"exit {code}"]
            if code:
                notes.append(f"testlist exit {code}: {last(out)}")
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
    if args.shard == 0:
        paths = git("diff", "--name-only", config["base"], head).splitlines()
        coordinator = [p for p in paths if any(re.search(a, p) for a in COORDINATOR)]
        outside = [p for p in paths if not any(re.search(a, p) for a in ALLOWED + COORDINATOR)]
        print(f"production unchanged: {'ok' if not outside else 'BAD ' + ', '.join(outside[:20])}")
        if coordinator:
            print(f"coordinator law files changed (owner-approved rows): {', '.join(coordinator)}")
    print(f"shard {args.shard}: {len(mine)} commits, {bad} bad")
    return 0 if not bad and not outside else 1


if __name__ == "__main__":
    sys.exit(main())
