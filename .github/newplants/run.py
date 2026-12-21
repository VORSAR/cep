"""Runs each new plant against the historical commit it belongs to.

    python3 -I -B .github/newplants/run.py [--map <map-id>] [--only <plant-id>]... [--logs <dir>] [--temp <dir>]

The plant files (<map-id>.json, the sprint's plant schema) and index.json (each plant's commit and the after-side
place, <file>:<line>, of the check it covers) sit beside this script. For each plant, in id order: a detached
temporary worktree at the plant's commit; the find text must occur exactly once in the plant's file; the after
test, run alone, must pass on the clean commit; with the find text replaced it must fail, and the failure must be
an assertion failure whose traceback (Python) or report (Go) names the covered check's place. One line per plant,
`ok <id>` or `BAD <id>: <why>`; exit 1 when any plant is BAD, 2 on an internal error. The worktree is removed
after each plant.

A Python test runs as the pytests row runs it at that commit: the pinned python3.15 under -I -B -X dev -W error and
the commit's own gate/runner/pyshim.py, from the worktree. A Go test runs as `go test -count=1 -run '^Name$'
./<pkg>` (a subtest as `^Name$/^sub$`), from the worktree, with the pinned go first on PATH.

Lives only on the throw-away s1-1c-13/reproof-newplants branch; never merged.
"""

import argparse
import contextlib
import glob
import json
import os
import re
import shutil
import signal
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
CAP_S = 1800  # one test run's wall clock; a proof driver runs the gate in a world of its own
GRACE_S = 10
SHIM_FLAGS = ("-I", "-B", "-X", "dev", "-W", "error")
SEPARATOR = "=" * 70


def pinned(root: str, name: str, binary: str) -> str:
    """The tools cache's one build of `name` whose digest tools.json names."""
    found = sorted(glob.glob(os.path.expanduser(f"~/.cache/vorsar/cep/tools/{name}-*/bin/{binary}")))
    with open(os.path.join(root, "tools.json"), encoding="utf-8") as f:
        pins = f.read()
    found = [p for p in found if p.split("/")[-3].rsplit("-", 1)[-1] in pins]
    if len(found) != 1:
        raise RuntimeError(f"pinned {name}: {found}")
    return found[0]


def git(root: str, *args: str) -> str:
    done = subprocess.run(["git", "-C", root, *args], stdin=subprocess.DEVNULL, capture_output=True, check=False)
    if done.returncode != 0:
        raise RuntimeError(f"git {' '.join(args)}: exit {done.returncode}: {done.stderr.decode(errors='replace')}")
    return done.stdout.decode("utf-8", errors="replace")


def kill_group(pid: int, sig: int) -> None:
    with contextlib.suppress(ProcessLookupError, PermissionError):
        os.killpg(pid, sig)


def run_capped(argv: list[str], cwd: str, env: dict[str, str], out: str, err: str) -> int | None:
    """The exit code, or None when the run passed its cap; the whole process group ends either way."""
    with open(out, "wb") as o, open(err, "wb") as e:
        proc = subprocess.Popen(
            argv, cwd=cwd, env=env, stdin=subprocess.DEVNULL, stdout=o, stderr=e, start_new_session=True
        )
        try:
            code: int | None = proc.wait(timeout=CAP_S)
        except subprocess.TimeoutExpired:
            kill_group(proc.pid, signal.SIGTERM)
            try:
                proc.wait(timeout=GRACE_S)
            except subprocess.TimeoutExpired:
                kill_group(proc.pid, signal.SIGKILL)
                proc.wait()
            code = None
        kill_group(proc.pid, signal.SIGKILL)  # a child the leader left behind
    return code


def read_text(path: str) -> str:
    with open(path, "rb") as f:
        return f.read().decode("utf-8", errors="replace")


def py_failure_names(stderr: str, place: str) -> bool:
    """A FAIL block (an assertion failure, not an ERROR) whose traceback holds a frame at `place`."""
    file, line = place.rsplit(":", 1)
    frame = re.compile(rf'File "[^"]*/{re.escape(file)}", line {line},')
    for block in stderr.split(SEPARATOR):
        body = block.lstrip("\n")
        if body.startswith("FAIL: ") and frame.search(body):
            return True
    return False


def go_failure_names(stdout: str, place: str) -> bool:
    """go test's report names the place as `<base>:<line>:` on a failing test's output line."""
    file, line = place.rsplit(":", 1)
    return f"{os.path.basename(file)}:{line}:" in stdout and "--- FAIL" in stdout


def test_argv(after: dict[str, str], wt: str, py: str, go: str, report: str) -> list[str]:
    if "py" in after:
        if "subtest" in after:
            raise RuntimeError("a Python after target runs as a whole test; name no subtest")
        return [py, *SHIM_FLAGS, os.path.join(wt, "gate", "runner", "pyshim.py"), wt, after["py"], report]
    pattern = f"^{re.escape(after['test'])}$"
    if "subtest" in after:
        pattern += "/" + "/".join(f"^{re.escape(level.replace(' ', '_'))}$" for level in after["subtest"].split("/"))
    return [go, "test", "-count=1", "-run", pattern, "./" + after["pkg"].removeprefix("./")]


def prove(root: str, plant: dict, where: dict, py: str, go: str, env: dict[str, str], temp: str, logs: str) -> str:
    """The empty string when the plant is caught as required, else why not."""
    work = tempfile.mkdtemp(prefix="newplant-", dir=temp)
    wt = os.path.join(work, "wt")
    tag = plant["id"].replace("#", "-")
    try:
        git(root, "worktree", "add", "-q", "--detach", wt, where["commit"])
        target = os.path.join(wt, plant["file"])
        with open(target, encoding="utf-8") as f:
            text = f.read()
        count = text.count(plant["find"])
        if count != 1:
            return f"find text occurs {count} times in {plant['file']} at {where['commit'][:12]}"
        runs = {}
        for side in ("control", "plant"):
            if side == "plant":
                with open(target, "w", encoding="utf-8") as f:
                    f.write(text.replace(plant["find"], plant["replace"], 1))
            out, err = (os.path.join(logs, f"{tag}.{side}.{s}") for s in ("stdout", "stderr"))
            argv = test_argv(plant["after"], wt, py, go, os.path.join(work, f"{side}.report"))
            runs[side] = (run_capped(argv, wt, env, out, err), read_text(out), read_text(err))
        control, plant_run = runs["control"], runs["plant"]
        if control[0] != 0:
            return f"the test does not pass on the clean commit (exit {control[0]})"
        if plant_run[0] is None:
            return "the planted run passed its cap"
        if plant_run[0] == 0:
            return "the test passes with the plant applied"
        named = (
            py_failure_names(plant_run[2], where["caught_at"])
            if "py" in plant["after"]
            else go_failure_names(plant_run[1], where["caught_at"])
        )
        if not named:
            return f"the planted run fails (exit {plant_run[0]}) but not as an assertion at {where['caught_at']}"
        return ""
    finally:
        if os.path.isdir(wt):
            subprocess.run(
                ["git", "-C", root, "worktree", "remove", "--force", wt],
                stdin=subprocess.DEVNULL,
                capture_output=True,
                check=False,
            )
        git(root, "worktree", "prune")
        shutil.rmtree(work, ignore_errors=True)


def load(maps: list[str]) -> list[tuple[dict, dict]]:
    with open(os.path.join(HERE, "index.json"), encoding="utf-8") as f:
        index = json.load(f)
    plants = []
    for name in sorted(os.listdir(HERE)):
        if not name.endswith(".json") or name == "index.json":
            continue
        map_id = name.removesuffix(".json")
        if maps and map_id not in maps:
            continue
        with open(os.path.join(HERE, name), encoding="utf-8") as f:
            data = json.load(f)
        if sorted(data) != ["plants", "schema"] or data["schema"] != 1:
            raise RuntimeError(f"{name}: the top level is exactly schema 1 and plants")
        for plant in data["plants"]:
            where = index.get(plant["id"])
            if where is None or where["map"] != map_id:
                raise RuntimeError(f"{name}: {plant['id']} has no index row for this map")
            plants.append((plant, where))
    return sorted(plants, key=lambda pw: pw[0]["id"])


def main(argv: list[str]) -> int:
    signal.signal(signal.SIGCHLD, signal.SIG_DFL)
    ap = argparse.ArgumentParser(prog="run.py")
    ap.add_argument("--map", action="append", default=[])
    ap.add_argument("--only", action="append", default=[])
    ap.add_argument("--logs", default="")
    ap.add_argument("--temp", default=os.environ.get("RUNNER_TEMP") or tempfile.gettempdir())
    args = ap.parse_args(argv)
    root = git(HERE, "rev-parse", "--show-toplevel").strip()
    py = pinned(root, "python-3.15.2", "python3.15")
    go = pinned(root, "go-go1.27.5", "go")
    env = {**os.environ, "PATH": os.pathsep.join([os.path.dirname(go), os.path.dirname(py), os.environ["PATH"]])}
    logs = args.logs or tempfile.mkdtemp(prefix="newplants-logs-", dir=args.temp)
    os.makedirs(logs, exist_ok=True)
    plants = [(p, w) for p, w in load(args.map) if not args.only or p["id"] in args.only]
    if not plants:
        raise RuntimeError("no plant selected")
    bad = 0
    for plant, where in plants:
        why = prove(root, plant, where, py, go, env, args.temp, logs)
        print(f"ok {plant['id']}" if not why else f"BAD {plant['id']}: {why}", flush=True)
        bad += 1 if why else 0
    print(f"{len(plants) - bad} ok, {bad} BAD; logs in {logs}", flush=True)
    return 1 if bad else 0


if __name__ == "__main__":
    try:
        sys.exit(main(sys.argv[1:]))
    except SystemExit:
        raise
    except (
        RuntimeError,
        OSError,
        ValueError,
        KeyError,
        TypeError,
    ) as e:  # an internal error is exit 2, never a verdict
        print(f"newplants: internal error: {type(e).__name__}: {e}", flush=True)
        print("exit: 2", flush=True)
        sys.exit(2)
