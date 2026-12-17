"""The smells row's test world: a repository whose `git`, `go` and `golangci-lint` are one fake (FAKE) answering
from a scenario, the `go list` package and report builders, the planted findings' texts, and World, which runs the row
once as the runner runs it."""

import json
import os
import subprocess
import sys
import tempfile
import unittest

from gate.runner import golangci
from gate.runner.tests.support_rows import DESIGN_TOML

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
ROW = os.path.join(REPO, "gate", "runner", "rows", "smells.py")
MODULE = "github.com/vorsar/cep"
ENABLED = [*golangci.LINTERS, "typecheck"]
CAP_S = 60

FAKE = r"""
import json, os, sys
name = os.path.basename(sys.argv[0])
scenario = json.load(open(os.environ["FAKE_SCENARIO"], encoding="utf-8"))
with open(os.environ["FAKE_LOG"], "a", encoding="utf-8") as log:
    env = {k: v for k, v in os.environ.items() if k.startswith(("GO", "CGO_")) or k == "GOLANGCI_LINT_CACHE"}
    log.write(json.dumps({"tool": name, "argv": sys.argv[1:], "cwd": os.getcwd(), "env": env}) + "\n")
if name == "git":
    key = "gomods" if "go.mod" in sys.argv else "tracked"
    sys.stdout.write("".join(p + "\0" for p in scenario[key]))
    sys.exit(0)
goos = os.environ.get("GOOS", "")
if name == "go":
    sys.stdout.write("".join(json.dumps(p) for p in scenario["golist"][goos]))
    sys.exit(0)
lint = scenario["lint"][goos]
path = next(a.split("=", 1)[1] for a in sys.argv if a.startswith("--output.json.path="))
if lint.get("raw") is not None:
    open(path, "w", encoding="utf-8").write(lint["raw"])
elif lint.get("report") is not None:
    open(path, "w", encoding="utf-8").write(json.dumps(lint["report"]))
sys.stderr.write(lint.get("stderr", ""))
sys.exit(lint["exit"])
"""


def package(rel_dir: str, *files: str, name: str = "", **extra: object) -> dict:
    """One `go list -e -json` object; Dir is filled in by the world."""
    pkg = {
        "Dir": rel_dir,
        "ImportPath": MODULE if rel_dir == "." else f"{MODULE}/{rel_dir}",
        "Name": name or ("cep" if rel_dir == "." else rel_dir.rsplit("/", 1)[-1]),
        "GoFiles": [f for f in files if not f.endswith("_test.go")],
        "TestGoFiles": [f for f in files if f.endswith("_test.go")],
    }
    pkg.update(extra)
    return pkg


def issue(file: str, line: int, linter: str, text: str, column: int = 2) -> dict:
    return {"FromLinter": linter, "Text": text, "Pos": {"Filename": file, "Line": line, "Column": column}}


def report(*issues: dict, enabled: list[str] | None = None, error: str = "", warnings: list[str] = ()) -> dict:
    rep: dict = {"Linters": [{"Name": n, "Enabled": True} for n in (ENABLED if enabled is None else enabled)]}
    if error:
        rep["Error"] = error
    if warnings:
        rep["Warnings"] = [{"Tag": "runner/source_code", "Text": w} for w in warnings]
    return {"Issues": list(issues) or None, "Report": rep}


def golangci_run(*issues: dict, **kw) -> dict:
    return {"exit": 1 if issues or kw.get("error") else 0, "report": report(*issues, **kw)}


PANIC = 'use of `panic` forbidden because "[panic]"'
FMTPRINT = 'use of `fmt.Println` forbidden because "[fmtprint]"'
GOCYCLO = "cyclomatic complexity 11 of func `F` is high (> 10)"
FUNLEN = "Function 'F' is too long (61 > 60)"


def size_exclusion(target: str, kind: str = "TEMP", expiry: str = "2026-12-14", cap: int = 9) -> dict:
    entry = {"target": target, "kind": kind, "reason": "size family not yet cleaned", "sprint": "S1.1c-5", "cap": cap}
    if kind == "TEMP":
        entry |= {"expiry": expiry, "issue": "S1.1c-5-1"}
    else:
        entry["ref"] = "docs/sprints/decisions.md"
    return entry


WAIVES_NOTHING = (
    "tools/allowlists/smells.json: internal/p gocyclo waives nothing: the package is clean for gocyclo; remove it"
)
UNCLAIMED = (
    "no package under linux or darwin claims it (_dir/, //go:build ignore, a nested module): move it or make it build"
)


class World(unittest.TestCase):
    """A repository, the fake tools, a scenario; `run` executes the row once and returns (exit, lines, calls)."""

    REPO_DIR = "repo"

    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = os.path.realpath(tmp.name)
        self.repo = os.path.join(self.root, self.REPO_DIR)
        self.bin = os.path.join(self.root, "bin")
        self.row_dir = os.path.join(self.root, "row")
        self.cache = os.path.join(self.root, "toolcache")
        for d in (self.repo, self.bin, self.row_dir, os.path.join(self.repo, "tools", "allowlists")):
            os.makedirs(d, exist_ok=True)
        with open(os.path.join(self.repo, golangci.CONFIG), "w", encoding="utf-8") as f:
            f.write(DESIGN_TOML)  # the pinned document DESIGN_TOML, never the committed file under test
        for tool in ("git", "go", "golangci-lint"):
            path = os.path.join(self.bin, tool)
            with open(path, "w", encoding="utf-8") as f:
                f.write(f"#!{sys.executable} -IB\n{FAKE}")
            os.chmod(path, 0o755)
        self.packages = {"linux": [package("internal/p", "p.go")], "darwin": [package("internal/p", "p.go")]}
        self.tracked = ["internal/p/p.go"]
        self.gomods = ["go.mod"]
        self.lint = {"linux": golangci_run(), "darwin": golangci_run()}
        self.smells: list[dict] = []
        self.generated: list[dict] = []

    def write_json(self, rel: str, doc: object) -> str:
        path = os.path.join(self.root, rel) if not rel.startswith("tools/") else os.path.join(self.repo, rel)
        with open(path, "w", encoding="utf-8") as f:
            json.dump(doc, f)
        return path

    def run_row(self, tier: str = "T1", files: list[str] | None = None, cwd: str | None = None):
        golist = {
            goos: [p | {"Dir": os.path.join(self.repo, p["Dir"]) if p["Dir"] != "." else self.repo} for p in pkgs]
            for goos, pkgs in self.packages.items()
        }
        scenario = {"tracked": self.tracked, "gomods": self.gomods, "golist": golist, "lint": self.lint}
        for rule, entries in (("smells", self.smells), ("generated", self.generated)):
            self.write_json(
                f"tools/allowlists/{rule}.json", {"schema": 1, "note": "x", "rule": rule, "entries": entries}
            )
        log = os.path.join(self.root, "calls.jsonl")
        if os.path.exists(log):
            os.unlink(log)
        files_path = os.path.join(self.root, "files.nul")
        with open(files_path, "wb") as f:
            f.write(b"".join(p.encode() + b"\0" for p in (self.tracked if files is None else files)))
        env = {
            "PATH": self.bin + os.pathsep + "/usr/bin:/bin",
            "HOME": self.root,
            "GATE_ROW_DIR": self.row_dir,
            "GATE_TIER": tier,
            "GOWORK": "off",
            "VORSAR_CEP_TOOLS_CACHE": self.cache,
            "FAKE_SCENARIO": self.write_json("scenario.json", scenario),
            "FAKE_LOG": log,
        }
        out_path = os.path.join(self.root, "row.stdout")
        with open(out_path, "wb") as out:
            code = subprocess.run(
                [sys.executable, "-I", "-B", "-X", "utf8", ROW, files_path],
                cwd=cwd or self.repo,
                env=env,
                stdin=subprocess.DEVNULL,
                stdout=out,
                stderr=subprocess.STDOUT,
                timeout=CAP_S,
                check=False,
            ).returncode
        with open(out_path, "rb") as f:
            lines = f.read().decode("utf-8", errors="replace").splitlines()
        calls = []
        if os.path.exists(log):
            with open(log, encoding="utf-8") as f:
                calls = [json.loads(line) for line in f]
        return code, lines, calls

    def faults(self, lines: list[str]) -> list[str]:
        return [line.removeprefix("failed: smells: ") for line in lines if line.startswith("failed: smells: ")]

    def assert_fault(self, expected: str, **kw) -> list[str]:
        code, lines, _ = self.run_row(**kw)
        self.assertEqual(code, 1, lines)
        self.assertIn(expected, self.faults(lines), lines)
        return lines

    def assert_green(self, **kw) -> list[str]:
        code, lines, _ = self.run_row(**kw)
        self.assertEqual((code, self.faults(lines)), (0, []), lines)
        return lines
